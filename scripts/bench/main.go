//go:build darwin || linux

// Run end-to-end CLI benchmarks on a full NCBI snapshot.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

var binary = flag.String("bin", "./taxogo", "CLI executable")
var runs = flag.Int("runs", 100, "fresh processes per scenario")
var records = flag.Int("records", 10000, "individual lookups and batch size (0 skips comparison)")
var only = flag.String("only", "", "run one named scenario, e.g. batch or count")

type scenario struct {
	name string
	args []string
}

var cases = []scenario{
	{"startup", []string{"version"}},
	{"get", []string{"get", "9606", "--fields", "taxid,name"}},
	{"resolve", []string{"resolve", "Homo sapiens"}},
	{"lineage", []string{"lineage", "9606"}},
	{"children", []string{"children", "9605"}},
	{"fanout", []string{"children", "500585"}},
	{"subtree", []string{"descendants", "40674", "--count"}},
	{"exact", []string{"search", "Homo", "--exact", "--count"}},
	{"prefix", []string{"search", "a", "--limit", "5"}},
	{"offset", []string{"search", "a", "--limit", "5", "--offset", "10000"}},
	{"count", []string{"search", "a", "--count"}},
}

func main() {
	flag.Parse()
	if *runs < 1 || *records < 0 {
		log.Fatal("invalid sample size")
	}
	db := os.Getenv("TAXOGO_DB")
	if db == "" {
		log.Fatal("set TAXOGO_DB explicitly")
	}
	var info struct {
		Snapshot string
		Data     struct {
			Format string `json:"index_format"`
		}
	}
	if err := json.Unmarshal(output("db", "info"), &info); err != nil {
		log.Fatal(err)
	}
	pin := info.Snapshot
	index := filepath.Join(db, "snapshots", strings.TrimPrefix(pin, "sha256:"), info.Data.Format, "index.sqlite")
	fmt.Printf("%s/%s %s snapshot=%s binary_bytes=%d index_bytes=%d version=%s\n", runtime.GOOS, runtime.GOARCH, runtime.Version(), pin, size(*binary), size(index), bytes.TrimSpace(output("version")))
	fmt.Printf("%-12s %8s %10s %10s %10s %10s %10s\n", "scenario", "n", "p50_ms", "p95_ms", "peak_MiB", "rows/s", "first_ms")
	matched := false
	selected := func(name string) bool {
		if *only != "" && *only != name {
			return false
		}
		matched = true
		return true
	}
	for _, c := range cases {
		if !selected(c.name) {
			continue
		}
		args := slices.Clone(c.args)
		if c.name != "startup" {
			args = append(args, "--snapshot", pin)
		}
		args = append(args, "--json")
		measure(c.name, args, *runs, 0)
	}
	if *records > 0 && selected("individual") {
		measure("individual", []string{"get", "9606", "--fields", "taxid,name", "--snapshot", pin, "--json"}, *records, 0)
	}
	if *records > 0 && selected("batch") {
		measure("batch", []string{"get", "--stdin", "--fields", "taxid,name", "--snapshot", pin, "--jsonl"}, 1, *records)
	}
	if !matched {
		log.Fatal("unknown or disabled scenario: ", *only)
	}
}

func output(args ...string) []byte {
	cmd := exec.Command(*binary, append(args, "--json")...)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	return data
}

func size(path string) int64 {
	s, err := os.Stat(path)
	if err != nil {
		log.Fatal(err)
	}
	return s.Size()
}

func measure(name string, args []string, n, batch int) {
	input := strings.Repeat("9606\n", batch)
	var peak int64
	var total, first time.Duration
	samples := make([]time.Duration, n)
	for i := -1; i < n; i++ { // Discard one warm-up, including for the batch.
		elapsed, latency, rss := sample(name, args, input, batch)
		if i < 0 {
			continue
		}
		if i == 0 {
			first = latency
		}
		samples[i] = elapsed
		total += elapsed
		peak = max(peak, rss)
	}
	slices.Sort(samples)
	pct := func(p int) float64 { return float64(samples[(n*p-1)/100]) / float64(time.Millisecond) }
	fmt.Printf("%-12s %8d %10.2f %10.2f %10.2f", name, n, pct(50), pct(95), float64(peak)/(1<<20))
	if name == "individual" || batch > 0 {
		fmt.Printf(" %10.1f %10.2f", float64(max(n, batch))/total.Seconds(), float64(first)/float64(time.Millisecond))
	}
	fmt.Println()
}

func sample(name string, args []string, input string, batch int) (time.Duration, time.Duration, int64) {
	cmd := exec.Command(*binary, args...)
	cmd.Stderr = os.Stderr
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		log.Fatal(err)
	}
	reader := bufio.NewReader(pipe)
	start := time.Now()
	if err = cmd.Start(); err != nil {
		log.Fatal(err)
	}
	_, err = reader.ReadBytes('\n')
	latency := time.Since(start)
	if err != nil {
		log.Fatalf("%s first record: %v", name, err)
	}
	for j := 1; j < batch; j++ {
		if _, err = reader.ReadBytes('\n'); err != nil {
			log.Fatalf("batch record %d: %v", j+1, err)
		}
	}
	if _, err = reader.ReadByte(); err != io.EOF {
		log.Fatalf("%s unexpected output", name)
	}
	if err = cmd.Wait(); err != nil {
		log.Fatal(err)
	}
	elapsed := time.Since(start)
	rss := cmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss
	if runtime.GOOS == "linux" {
		rss *= 1024
	}

	return elapsed, latency, rss
}
