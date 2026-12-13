package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func checkTree(t *testing.T, run func(int, ...string) string, pin string) {
	type object = map[string]any
	decode := func(raw string) object {
		t.Helper()
		var result object
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	text := run(0, "tree", "1", "--snapshot", pin)
	if text != "root [1, no rank]\n└── Homo [9605, genus]\n    └── Homo sapiens [9606, species]\n" {
		t.Fatal(text)
	}
	if got := run(0, "tree", "9605", "--newick"); got != "('Homo sapiens|9606')'Homo|9605'[snapshot="+pin+",truncated=false];\n" {
		t.Fatal(got)
	}
	if got := run(0, "tree", "9605", "--newick", "--depth", "0"); got != "'Homo|9605'[snapshot="+pin+",truncated=true,omitted_children=1];\n" {
		t.Fatal(got)
	}
	if got := run(0, "tree", "9605", "--tsv", "--fields", "taxid,parent,level"); got != "taxid\tparent\tlevel\n9605\t\\N\t0\n9606\t9605\t1\n" {
		t.Fatal(got)
	}
	page := decode(run(0, "tree", "1", "--limit", "2", "--fields", "taxid,omitted_children", "--jsonl"))
	want := object{"root": 1.0, "depth": 2.0, "limit": 2.0, "truncated": true, "nodes": []any{object{"taxid": 1.0, "omitted_children": 0.0}, object{"taxid": 9605.0, "omitted_children": 1.0}}}
	if page["snapshot"] != pin || !reflect.DeepEqual(page["data"], want) {
		t.Fatal(page)
	}
	leaf := decode(run(0, "tree", "101", "--json", "--depth", "64", "--limit", "1000"))
	data := leaf["data"].(object)
	if !reflect.DeepEqual(leaf["redirect"], object{"from": 101.0, "to": 9606.0}) || data["root"] != 9606.0 || data["truncated"] != false || len(data["nodes"].([]any)) != 1 {
		t.Fatal(leaf)
	}
	for _, args := range [][]string{{"--depth", "-1"}, {"--depth", "65"}, {"--limit", "0"}, {"--limit", "1001"}, {"--newick"}, {"--offset", "1"}, {"--limit", "2", "--limit", "2"}} {
		result := decode(run(2, append([]string{"tree", "1", "--json"}, args...)...))
		if result["error"].(object)["code"] != "USAGE" {
			t.Fatal(args, result)
		}
	}
	run(2, "tree", "1", "--fields", "name")
	run(2, "tree", "1", "--tsv", "--newick")
	run(2, "tree", "1", "--fields", "bad", "--json")
	run(3, "tree", "102", "--json")
	desc := decode(run(0, "schema", "tree", "--json"))["data"].(object)
	opts := desc["options"].(object)
	if desc["requires_db"] != true || desc["success_schema"] == nil || opts["--depth"].(object)["maximum"] != 64.0 || opts["--limit"].(object)["maximum"] != 1000.0 || !reflect.DeepEqual(desc["formats"], []any{"text", "json", "jsonl", "tsv", "newick", "bundle"}) {
		t.Fatal(desc)
	}
}
