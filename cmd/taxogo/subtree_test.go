package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func checkConnection(t *testing.T, run func(int, ...string) string, pin, bin string) {
	checkSimplified(t, run, pin)
	type obj = map[string]any
	decode := func(data string) obj {
		t.Helper()
		var o obj
		if err := json.Unmarshal([]byte(data), &o); err != nil {
			t.Fatal(err)
		}
		return o
	}
	if got := run(0, "subtree", "9606", "1", "--snapshot", pin); got != "root [1, no rank] *\n└── Homo [9605, genus]\n    └── Homo sapiens [9606, species] *\n" {
		t.Fatal(got)
	}
	if got := run(0, "subtree", "9605", "--newick"); got != "'Homo|9605'[snapshot="+pin+",truncated=false,selected=true];\n" {
		t.Fatal(got)
	}
	if got := run(0, "subtree", "9606", "9605", "--newick"); got != "('Homo sapiens|9606'[selected=true])'Homo|9605'[snapshot="+pin+",truncated=false,selected=true];\n" {
		t.Fatal(got)
	}
	if got := run(0, "subtree", "9606", "1", "--tsv", "--fields", "taxid,parent,level,selected"); got != "taxid\tparent\tlevel\tselected\n1\t\\N\t0\ttrue\n9605\t1\t1\tfalse\n9606\t9605\t2\ttrue\n" {
		t.Fatal(got)
	}
	got := decode(run(0, "subtree", "101", "9605", "9606", "101", "--fields", "taxid,parent,selected", "--jsonl", "--limit", "2"))
	expected := obj{"root": 9605.0, "inputs": []any{101.0, 9605.0, 9606.0, 101.0}, "limit": 2.0, "nodes": []any{
		obj{"taxid": 9605.0, "parent": nil, "selected": true}, obj{"taxid": 9606.0, "parent": 9605.0, "selected": true}}}
	if got["snapshot"] != pin || !reflect.DeepEqual(got["data"], expected) || !reflect.DeepEqual(got["redirects"], []any{
		obj{"position": 1.0, "from": 101.0, "to": 9606.0}, obj{"position": 4.0, "from": 101.0, "to": 9606.0}}) {
		t.Fatal(got)
	}
	for _, args := range [][]string{{}, {"1", "--stdin"}, {"1", "--depth", "0"}, {"1", "--limit", "0"}, {"1", "--limit", "1001"}, {"1", "--newick", "--json"}, {"1", "--fields", "name"}, {"1", "--fields", "omitted_children", "--json"}} {
		run(2, append([]string{"subtree"}, args...)...)
	}
	if problem := decode(run(2, "subtree", "9606", "1", "--limit", "2", "--json"))["error"].(obj); problem["code"] != "TREE_LIMIT" {
		t.Fatal(problem)
	}
	for _, id := range []string{"999", "102"} {
		problem := decode(run(3, "subtree", "1", "101", id, "--json"))["error"].(obj)
		if problem["details"].(obj)["position"] != 3.0 {
			t.Fatal(problem)
		}
	}
	stdin := func(input string, status int) string {
		t.Helper()
		c := exec.Command(bin, "subtree", "--stdin", "--snapshot", pin, "--json")
		c.Stdin = strings.NewReader(input)
		var stdout, stderr bytes.Buffer
		c.Stdout = &stdout
		c.Stderr = &stderr
		err := c.Run()
		if c.ProcessState == nil || c.ProcessState.ExitCode() != status {
			t.Fatal(err, stderr.String())
		}
		if status == 0 {
			return stdout.String()
		}
		if stdout.Len() > 0 {
			t.Fatal("partial output", stdout.String())
		}
		return stderr.String()
	}
	if stdin("9605\r\n9606", 0) != run(0, "subtree", "9605", "9606", "--json") {
		t.Fatal("stdin disagrees with arguments")
	}
	for _, tc := range []struct{ input, code string }{
		{"", "USAGE"}, {"1\n\n", "INVALID_TAXID"}, {"1\n" + strings.Repeat("3", 65537), "INPUT_TOO_LONG"}, {strings.Repeat("1\n", 1001), "USAGE"},
	} {
		if problem := decode(stdin(tc.input, 2))["error"].(obj); problem["code"] != tc.code {
			t.Fatal(problem)
		}
	}
	if problem := decode(stdin("1\n102\n", 3))["error"].(obj); problem["code"] != "DELETED_TAXID" || problem["details"].(obj)["position"] != 2.0 {
		t.Fatal(problem)
	}
	if len(decode(stdin(strings.Repeat("1\n", 1000), 0))["data"].(obj)["nodes"].([]any)) != 1 {
		t.Fatal("duplicate inputs")
	}
	desc := decode(run(0, "schema", "subtree", "--json"))["data"].(obj)
	if desc["options"].(obj)["--simplify"] == nil || desc["fields"].(obj)["collapsed_taxids"].(obj)["items"] == nil || desc["fields"].(obj)["selected"] == nil || desc["supports_stdin"] != true || desc["stdin"].(obj)["atomic"] != true || desc["max_arguments"] != 1000.0 || desc["options"].(obj)["--depth"] != nil {
		t.Fatal(desc)
	}
}

func checkSimplified(t *testing.T, run func(int, ...string) string, pin string) {
	t.Helper()
	args := []string{"subtree", "1", "9606", "--simplify"}
	if got := run(0, args...); got != "root [1, no rank] *\n└── … (1 hidden) ── Homo sapiens [9606, species] *\n" {
		t.Fatal(got)
	}
	if got := run(0, append(args, "--newick")...); got != "('Homo sapiens|9606'[selected=true,collapsed_taxids=9605])'root|1'[snapshot="+pin+",truncated=false,simplified=true,selected=true];\n" {
		t.Fatal(got)
	}
	if got := run(0, append(args, "--tsv", "--fields", "taxid,parent,level,collapsed_taxids")...); got != "taxid\tparent\tlevel\tcollapsed_taxids\n1\t\\N\t0\t[]\n9606\t1\t1\t[9605]\n" {
		t.Fatal(got)
	}
	got := run(0, "subtree", "1", "101", "9606", "--simplify", "--jsonl")
	for _, fragment := range []string{`"simplified":true`, `"inputs":[1,101,9606]`, `"collapsed_taxids":[]`, `"collapsed_taxids":[9605]`, `"redirects":[{"from":101,"position":2,"to":9606}]`} {
		if !strings.Contains(got, fragment) {
			t.Fatal(got)
		}
	}
	if got := run(0, "subtree", "1", "9605", "9606", "--simplify", "--tsv", "--fields", "taxid,selected"); got != "taxid\tselected\n1\ttrue\n9605\ttrue\n9606\ttrue\n" {
		t.Fatal(got)
	}
	if got := run(2, append(args, "--limit", "2", "--json")...); !strings.Contains(got, "TREE_LIMIT") {
		t.Fatal(got)
	}
	run(2, "tree", "1", "--simplify")
}
