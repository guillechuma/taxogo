package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guillechuma/taxogo/internal/testfixture"
)

func TestServe(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "taxogo")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	run := func(code int, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return string(out)
	}
	t.Setenv("TAXOGO_DB", filepath.Join(dir, "db"))
	var desc struct {
		Data struct {
			Options map[string]map[string]any
			Stdin   map[string]any
		}
	}
	if err := json.Unmarshal([]byte(run(0, "schema", "serve", "--json")), &desc); err != nil {
		t.Fatal(err)
	}
	opts := desc.Data.Options
	if opts["--port"]["maximum"] != 65535.0 || opts["--selection"]["min_arguments_without_stdin"] != 1.0 ||
		opts["--full"]["min_arguments_without_stdin"] != 1.0 || desc.Data.Stdin["positional_arguments"] != 0.0 {
		t.Fatal("incorrect serve constraints", desc.Data)
	}
	run(2, "serve", "--host", "0.0.0.0")
	run(2, "serve", "--port", "65536")
	run(2, "serve", "--port", "0", "--port", "1")
	run(2, "serve", "--jsonl")
	run(2, "serve", "01")
	run(4, "serve")
	archive := filepath.Join(dir, "data.tar.gz")
	members := testfixture.Members()
	// The inputs alone fit the budget, but their shared parent needs one more node.
	var nodes, names strings.Builder
	var tips []string
	for i := range 1000 {
		id := strconv.Itoa(20000 + i)
		tips = append(tips, id)
		nodes.WriteString(testfixture.Node(id, "1", "species"))
		names.WriteString(id + "\t|\tTip " + id + "\t|\t\t|\tscientific name\t|\n")
	}
	members["nodes.dmp"] += nodes.String()
	members["names.dmp"] += names.String()
	if err := testfixture.Archive(archive, members); err != nil {
		t.Fatal(err)
	}
	run(0, "init", "--from", archive)
	if out := run(2, append([]string{"serve", "--json"}, tips...)...); !strings.Contains(out, `"code":"TREE_LIMIT"`) || strings.Contains(out, "http://") || strings.Contains(out, "increase the limit") {
		t.Fatal(out)
	}
	run(4, "serve", "--snapshot", "sha256:"+strings.Repeat("0", 64))
	run(3, "serve", "102")
	run(2, "serve", "--selection")
	run(2, "serve", "--full")
	run(2, "serve", "--stdin", "1")
	run(2, "serve", "--stdin")
	run(2, append([]string{"serve"}, strings.Fields(strings.Repeat("1 ", 1001))...)...)
	for _, bad := range []string{"01", "102", "999"} {
		code := 3
		if bad == "01" {
			code = 2
		}
		if out := run(code, "serve", "1", bad, "--json"); !strings.Contains(out, `"position":2`) || strings.Contains(out, "http://") {
			t.Fatal(out)
		}
	}
	cmd := exec.CommandContext(ctx, bin, "serve", "101", "--json")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var ready struct {
		Data struct {
			URL         string
			Taxid, Root int
		}
		Redirect struct{ From, To int }
		Snapshot string
	}
	if err = json.Unmarshal(line, &ready); err != nil || ready.Data.Taxid != 101 || ready.Data.Root != 9606 || ready.Redirect.From != 101 || ready.Redirect.To != 9606 || !strings.HasPrefix(ready.Data.URL, "http://127.0.0.1:") {
		t.Fatalf("%s %v", line, err)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", ready.Data.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if req.URL.Query().Get("snapshot") != ready.Snapshot {
		t.Fatal("unpinned URL")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.Status)
	}
	run(5, "serve", "--port", req.URL.Port())
	if err = cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if reader.Buffered() != 0 {
		t.Fatal("unexpected output")
	}
	if err = cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 130 || stderr.Len() != 0 {
		t.Fatalf("shutdown: %v %s", err, stderr.String())
	}
	checkSelectionLaunch(t, ctx, bin, ready.Snapshot)
}

func checkSelectionLaunch(t *testing.T, ctx context.Context, bin, pin string) {
	t.Helper()
	for _, tc := range []struct {
		args            []string
		stdin, fragment string
		full            bool
	}{
		{[]string{"101", "1", "9606", "101"}, "", "#selection=101,1,9606,101", false},
		{[]string{"--stdin", "--full"}, "101\n1\n9606\n101", "#selection=101,1,9606,101&full=1", true},
		{[]string{"--selection", "101"}, "", "#selection=101", false},
	} {
		cmd := exec.CommandContext(ctx, bin, append([]string{"serve", "--snapshot", pin, "--json"}, tc.args...)...)
		cmd.Stdin = strings.NewReader(tc.stdin)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(out)
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		if err = cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 130 || stderr.Len() != 0 || reader.Buffered() != 0 {
			t.Fatal(err, stderr.String())
		}
		var ready struct {
			Snapshot string
			Data     struct {
				URL, View        string
				Taxid, Root      int
				Simplified       bool
				Inputs, Selected []int
			}
			Redirects []struct{ Position, From, To int }
		}
		if err = json.Unmarshal(line, &ready); err != nil {
			t.Fatal(err)
		}
		d := ready.Data
		if ready.Snapshot != pin || d.View != "selection" || d.Simplified == tc.full || d.Root != d.Taxid || !strings.HasSuffix(d.URL, tc.fragment) || len(ready.Redirects) == 0 || ready.Redirects[0].Position != 1 || ready.Redirects[0].To != 9606 {
			t.Fatal(string(line))
		}
		if len(d.Inputs) == 1 {
			if tc.fragment != "#selection=101" || d.Root != 9606 || !slices.Equal(d.Selected, []int{9606}) {
				t.Fatal(string(line))
			}
		} else if d.Root != 1 || !slices.Equal(d.Inputs, []int{101, 1, 9606, 101}) || !slices.Equal(d.Selected, []int{9606, 1}) || len(ready.Redirects) != 2 || ready.Redirects[1].Position != 4 {
			t.Fatal(string(line))
		}
	}
}
