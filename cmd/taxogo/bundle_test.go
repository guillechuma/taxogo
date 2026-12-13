package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func checkBundles(t *testing.T, run func(int, ...string) string, pin, bin string) {
	t.Helper()
	for _, tc := range []struct {
		args             []string
		fields, portable string
	}{
		{[]string{"tree", "9605"}, "omitted_children", "(taxid9606)taxid9605;\n"},
		{[]string{"tree", "9606"}, "omitted_children", "taxid9606;\n"},
		{[]string{"subtree", "1", "9606"}, "selected,collapsed_taxids", "((taxid9606)taxid9605)taxid1;\n"},
		{[]string{"subtree", "1", "9606", "--simplify"}, "selected,collapsed_taxids", "(taxid9606)taxid1;\n"},
	} {
		query := func(flags ...string) string {
			t.Helper()
			return run(0, append(tc.args, flags...)...)
		}
		raw := query("--bundle")
		if raw != query("--bundle", "--snapshot", pin) {
			t.Fatal("non-reproducible archive", tc.args)
		}
		z, err := zip.NewReader(strings.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		fields := "taxid,parent,level,name,rank,child_count," + tc.fields + ",portable_id,direct_parent,edge_count"
		files := []struct{ name, content string }{
			{"tree.json", query("--json", "--fields", fields)},
			{"nodes.tsv", query("--tsv", "--fields", fields)},
			{"tree.nwk", query("--newick")},
			{"portable.nwk", tc.portable},
		}
		if len(z.File) != len(files) || query("--newick", "--portable") != tc.portable {
			t.Fatal(tc.args)
		}
		for i, want := range files {
			f := z.File[i]
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(r)
			r.Close()
			if err != nil || f.Name != want.name || string(data) != want.content {
				t.Fatalf("%v %s: %v %q", tc.args, f.Name, err, data)
			}
		}
	}
	if got := run(0, "subtree", "1", "9606", "--simplify", "--tsv", "--fields", "portable_id,parent,direct_parent,edge_count"); got != "portable_id\tparent\tdirect_parent\tedge_count\ntaxid1\t\\N\t\\N\t0\ntaxid9606\t1\t9605\t2\n" {
		t.Fatal(got)
	}
	if got := run(0, "tree", "9605", "--tsv", "--fields", "parent,direct_parent,edge_count"); got != "parent\tdirect_parent\tedge_count\n\\N\t1\t0\n9605\t9605\t1\n" {
		t.Fatal(got)
	}
	for _, name := range []string{"tree", "subtree"} {
		for _, flags := range [][]string{{"--portable"}, {"--portable", "--tsv"}, {"--bundle", "--newick"}, {"--bundle", "--json"}, {"--bundle", "--jsonl"}, {"--bundle", "--tsv"}, {"--bundle", "--fields", "name"}} {
			run(2, append([]string{name, "1"}, flags...)...)
		}
		type obj = map[string]any
		var schema obj
		if err := json.Unmarshal([]byte(run(0, "schema", name, "--json")), &schema); err != nil {
			t.Fatal(err)
		}
		data := schema["data"].(obj)
		opts := data["options"].(obj)
		if !reflect.DeepEqual(opts["--portable"].(obj)["requires"], []any{"--newick"}) || len(opts["--bundle"].(obj)["files"].([]any)) != 4 || !reflect.DeepEqual(data["fields"].(obj)["direct_parent"].(obj)["type"], []any{"integer", "null"}) {
			t.Fatal(name, "missing export metadata")
		}
	}
	run(2, "subtree", "1", "9606", "--bundle", "--limit", "2")

	// Merged inputs can produce stderr notices. Keep stdout a valid archive,
	// with all redirect positions preserved in the JSON record.
	cmd := exec.Command(bin, "subtree", "--stdin", "--simplify", "--bundle", "--snapshot", pin)
	cmd.Stdin = strings.NewReader("1\n101\n9606\n")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	record, err := z.Open("tree.json")
	if err != nil {
		t.Fatal(err)
	}
	defer record.Close()
	got, err := io.ReadAll(record)
	want := run(0, "subtree", "1", "101", "9606", "--simplify", "--json", "--fields", "taxid,parent,level,name,rank,child_count,selected,collapsed_taxids,portable_id,direct_parent,edge_count")
	if err != nil || string(got) != want {
		t.Fatal(err, string(got))
	}
	truncated := run(0, "tree", "1", "--depth", "0", "--bundle")
	if !strings.Contains(truncated, `"truncated":true`) || !strings.Contains(truncated, "omitted_children=1") {
		t.Fatal("bundle lost cutoff metadata")
	}
	var warning bytes.Buffer
	cmd = exec.Command(bin, "tree", "1", "--depth", "0", "--newick", "--portable")
	cmd.Stderr = &warning
	if out, err := cmd.Output(); err != nil || string(out) != "taxid1;\n" || !strings.Contains(warning.String(), "truncated") {
		t.Fatal(err, string(out), warning.String())
	}
}
