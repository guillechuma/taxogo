package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/guillechuma/taxogo/internal/cli"
	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

func batchFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "dump.gz")
	members := testfixture.Members()
	members["names.dmp"] += "9605\t|\tshared\t|\t\t|\tsynonym\t|\n9606\t|\tshared\t|\t\t|\tsynonym\t|\n"
	if err := testfixture.Archive(file, members); err != nil {
		t.Fatal(err)
	}
	pin, err := importer.Install(t.Context(), dir, file)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TAXOGO_DB", dir)
	return pin
}

type responseLine struct {
	Line     int
	Snapshot string
	Data     map[string]int
	Error    struct {
		Code    string
		Details struct{ Candidates []json.RawMessage }
	}
	Redirect *struct{ From, To int }
}

func TestBatch(t *testing.T) {
	pin := batchFixture(t)
	run := func(code int, input string, args ...string) []responseLine {
		t.Helper()
		var out, stderr bytes.Buffer
		status := cli.Run(t.Context(), append(args, "--stdin", "--jsonl", "--fields", "taxid", "--snapshot", pin), strings.NewReader(input), &out, &stderr)
		if status != code || stderr.Len() != 0 {
			t.Fatal(status, stderr.String())
		}
		var rows []responseLine
		for out.Len() > 0 {
			line, err := out.ReadBytes('\n')
			var r responseLine
			if err != nil || json.Unmarshal(line, &r) != nil || r.Line != len(rows)+1 || r.Snapshot != pin {
				t.Fatalf("invalid response %q", line)
			}
			if (r.Data != nil) == (r.Error.Code != "") {
				t.Fatal(r)
			}
			rows = append(rows, r)
		}
		return rows
	}
	if rows := run(0, "", "get"); len(rows) != 0 {
		t.Fatal(rows)
	}
	rows := run(6, "101\r\n9606\n\n999\n102\n 1\n\xff\n9606", "get")
	if len(rows) != 8 || rows[0].Redirect == nil || rows[0].Redirect.To != 9606 || rows[1].Redirect != nil || rows[7].Data["taxid"] != 9606 {
		t.Fatal(rows)
	}
	for i, want := range []string{"INVALID_TAXID", "UNKNOWN_TAXID", "DELETED_TAXID", "INVALID_TAXID", "INVALID_TAXID"} {
		if rows[i+2].Error.Code != want {
			t.Fatal(rows)
		}
	}
	rows = run(6, "shared\nunknown\n\xff\n \nhuman", "resolve")
	if len(rows) != 5 || rows[0].Error.Code != "AMBIGUOUS_NAME" || len(rows[0].Error.Details.Candidates) != 2 || rows[1].Error.Code != "NAME_NOT_FOUND" || rows[2].Error.Code != "INVALID_NAME" || rows[3].Error.Code != "INVALID_NAME" || rows[4].Data["taxid"] != 9606 {
		t.Fatal(rows)
	}
	if rows = run(0, "shared\n", "resolve", "--rank", "genus"); rows[0].Data["taxid"] != 9605 {
		t.Fatal(rows)
	}
	boundary := strings.Repeat(" ", 65536-len("human")) + "human"
	rows = run(6, boundary+"\r\n"+boundary+"x\n"+strings.Repeat("a", 1<<20)+"\nhuman\n"+boundary+"x", "resolve")
	if len(rows) != 5 || rows[0].Data["taxid"] != 9606 || rows[3].Data["taxid"] != 9606 {
		t.Fatal(rows)
	}
	for _, i := range []int{1, 2, 4} {
		if rows[i].Error.Code != "INPUT_TOO_LONG" {
			t.Fatal(rows[i])
		}
	}
	if rows = run(6, "bad\nbad\n", "get"); len(rows) != 2 {
		t.Fatal(rows)
	}
}

func TestBatchFatal(t *testing.T) {
	batchFixture(t)
	var out, stderr bytes.Buffer
	input := io.MultiReader(strings.NewReader("bad\n"), iotest.ErrReader(errors.New("failed input")))
	args := []string{"get", "--stdin", "--jsonl"}
	if status := cli.Run(t.Context(), args, input, &out, &stderr); status != 5 || !strings.Contains(out.String(), "INVALID_TAXID") || !strings.Contains(stderr.String(), "IO_ERROR") {
		t.Fatal(status, out.String(), stderr.String())
	}
	if status := cli.Run(t.Context(), args, strings.NewReader("1\n"), brokenPipe{}, io.Discard); status != 5 {
		t.Fatal(status)
	}
}

func TestIdleBatchCancellation(t *testing.T) {
	batchFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	in, writer := io.Pipe()
	defer writer.Close()
	defer in.Close()
	done := make(chan int, 1)
	go func() { done <- cli.Run(ctx, []string{"get", "--stdin", "--jsonl"}, in, io.Discard, io.Discard) }()
	if _, err := io.WriteString(writer, "1\n"); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case status := <-done:
		if status != 130 {
			t.Fatal(status)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("blocked on stdin after cancellation")
	}
}

type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
