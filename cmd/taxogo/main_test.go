package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guillechuma/taxogo/internal/testfixture"
)

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "taxogo")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	db := filepath.Join(dir, "demo database")
	t.Setenv("TAXOGO_DB", db)
	run := func(status int, args ...string) string {
		t.Helper()
		cmd := exec.Command(bin, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		if cmd.ProcessState.ExitCode() != status {
			t.Fatalf("%v: got %d want %d: %s %s", args, cmd.ProcessState.ExitCode(), status, stdout.String(), stderr.String())
		}
		if status != 0 {
			if stdout.Len() > 0 {
				t.Fatalf("failure wrote stdout: %s", stdout.String())
			}
			return stderr.String()
		}
		if stderr.Len() > 0 {
			t.Fatalf("success wrote stderr: %s", stderr.String())
		}
		return stdout.String()
	}
	type object = map[string]any
	decode := func(data string) object {
		t.Helper()
		var obj object
		if err := json.Unmarshal([]byte(data), &obj); err != nil || obj["schema_version"] != float64(1) {
			t.Fatalf("invalid envelope %q", data)
		}
		return obj
	}
	archive := filepath.Join(dir, "taxdump.tar.gz")
	members := testfixture.Members()
	members["names.dmp"] += "9605\t|\tshared\t|\t\t|\tsynonym\t|\n9606\t|\tshared\t|\t\t|\tsynonym\t|\n"
	if err := testfixture.Archive(archive, members); err != nil {
		t.Fatal(err)
	}

	init := decode(run(0, "init", "--from", archive, "--json"))
	info := decode(run(0, "db", "info", "--snapshot", init["snapshot"].(string), "--json"))
	if !reflect.DeepEqual(init, info) || info["data"].(object)["current_count"] != 3.0 {
		t.Fatal(info)
	}
	if !reflect.DeepEqual(init, decode(run(0, "init", "--json"))) {
		t.Fatal("init changed snapshot")
	}
	decode(run(0, "schema", "db", "info", "--json"))
	if decode(run(0, "get", "101", "--json"))["data"].(object)["taxid"] != 9606.0 {
		t.Fatal("merged ID")
	}
	pin := init["snapshot"].(string)
	t.Run("tree", func(t *testing.T) { checkTree(t, run, pin) })
	t.Run("subtree", func(t *testing.T) { checkConnection(t, run, pin, bin) })
	t.Run("tree exports", func(t *testing.T) { checkBundles(t, run, pin, bin) })
	t.Run("agent skill", func(t *testing.T) { checkSkill(t, run, pin) })
	if got := run(0, "lineage", "9606", "--fields", "name,parent", "--tsv"); got != "name\tparent\nroot\t\\N\nHomo\t1\nHomo sapiens\t9605\n" {
		t.Fatal(got)
	}
	if got := run(0, "children", "9606", "--fields", "rank,name", "--tsv"); got != "rank\tname\n" {
		t.Fatal(got)
	}
	if got := run(0, "search", "Homo", "--count", "--tsv"); got != "count\n2\n" {
		t.Fatal(got)
	}
	if got := run(0, "parent", "1", "--fields", "name", "--tsv"); got != "name\n" {
		t.Fatal(got)
	}
	if got := run(0, "search", "Homo", "--limit", "1", "--jsonl"); strings.Count(got, "\n") != 1 || decode(got)["page"].(object)["next_offset"] != 1.0 {
		t.Fatal(got)
	}
	if got := run(0, "get", "101", "--jsonl"); got != run(0, "get", "101", "--json") {
		t.Fatal(got)
	}
	if decode(run(2, "get", "1", "--jsonl", "--tsv"))["error"].(object)["code"] != "USAGE" {
		t.Fatal("mixed formats")
	}

	for _, tc := range []struct {
		id, fields string
		want       object
	}{
		{"9606", "", object{"taxid": 9606.0, "name": "Homo sapiens", "rank": "species", "parent": 9605.0}},
		{"1", "parent,depth,is_leaf", object{"parent": nil, "depth": 0.0, "is_leaf": false}},
		{"101", "name,child_count,is_leaf", object{"name": "Homo sapiens", "child_count": 0.0, "is_leaf": true}},
	} {
		args := []string{"get", tc.id, "--json"}
		if tc.fields != "" {
			args = append(args, "--fields", tc.fields)
		}
		obj := decode(run(0, args...))
		if obj["snapshot"] != pin || !reflect.DeepEqual(obj["data"], tc.want) {
			t.Fatalf("%v: %v", args, obj)
		}
		if tc.id == "101" && !reflect.DeepEqual(obj["redirect"], object{"from": 101.0, "to": 9606.0}) {
			t.Fatalf("redirect: %v", obj)
		}
	}
	if got := run(0, "get", "9606", "--fields", "name,taxid"); got != "name\tHomo sapiens\ntaxid\t9606\n" {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		status     int
		code, args string
	}{
		{2, "INVALID_TAXID", "get 01"},
		{2, "INVALID_FIELD", "get 1 --fields matched_name"},
		{2, "USAGE", "search Homo --count --limit 10"},
		{2, "USAGE", "search Homo --offset -1"},
		{2, "USAGE", "search Homo --limit 1001"},
		{2, "USAGE", "resolve Homo --limit 1"},
		{3, "NAME_NOT_FOUND", "resolve Hom"},
		{2, "INVALID_FIELD", "get 1 --fields name,name"},
		{2, "INVALID_FIELD", "get 1 --fields missing"},
		{2, "USAGE", "get 1 --fields rank --fields name"},
		{2, "USAGE", "get 1 --unknown"},
		{2, "USAGE", "get"},
		{3, "DELETED_TAXID", "get 102"},
		{3, "UNKNOWN_TAXID", "get 999"},
		{4, "SNAPSHOT_NOT_FOUND", "get 1 --snapshot sha256:" + strings.Repeat("0", 64)},
	} {
		obj := decode(run(tc.status, append(strings.Fields(tc.args), "--json")...))
		if obj["error"].(object)["code"] != tc.code {
			t.Fatalf("%v: %v", tc, obj)
		}
	}

	first := decode(run(0, "search", "HOMO", "--limit", "1", "--fields", "taxid,match_type", "--json"))
	if first["snapshot"] != pin || !reflect.DeepEqual(first["data"], []any{object{"taxid": 9605.0, "match_type": "exact"}}) || first["page"].(object)["next_offset"] != 1.0 {
		t.Fatal(first)
	}
	second := decode(run(0, "search", "Homo", "--limit", "1", "--offset", "1", "--snapshot", pin, "--json"))
	hit := second["data"].([]any)[0].(object)
	if hit["taxid"] != 9606.0 || hit["match_type"] != "prefix" || second["page"].(object)["next_offset"] != nil {
		t.Fatal(second)
	}
	empty := decode(run(0, "search", "Hom", "--exact", "--json"))
	if !reflect.DeepEqual(empty["data"], []any{}) || empty["page"].(object)["returned"] != 0.0 {
		t.Fatal(empty)
	}
	count := decode(run(0, "search", "Homo", "--count", "--rank", "species", "--json"))
	if count["page"] != nil || count["data"].(object)["count"] != 1.0 {
		t.Fatal(count)
	}
	resolved := decode(run(0, "resolve", "  hUmAn ", "--name-class", "common name", "--fields", "taxid,matched_name", "--json"))
	if !reflect.DeepEqual(resolved["data"], object{"taxid": 9606.0, "matched_name": "human"}) {
		t.Fatal(resolved)
	}
	ambiguous := decode(run(3, "resolve", "shared", "--json"))["error"].(object)
	details := ambiguous["details"].(object)
	if ambiguous["code"] != "AMBIGUOUS_NAME" || details["has_more"] != false || len(details["candidates"].([]any)) != 2 {
		t.Fatal(ambiguous)
	}
	if text := run(0, "resolve", "shared", "--rank", "species", "--fields", "name"); text != "name\tHomo sapiens\n" {
		t.Fatal(text)
	}
	t.Run("stream before EOF", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "get", "--stdin", "--jsonl", "--fields", "taxid")
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(out)
		for i, input := range []string{"9606", "bad", "1"} {
			if _, err = io.WriteString(in, input+"\n"); err != nil {
				t.Fatal(err)
			}
			raw, err := reader.ReadBytes('\n')
			if err != nil {
				t.Fatal(err)
			}
			var line object
			if err = json.Unmarshal(raw, &line); err != nil || line["line"] != float64(i+1) || (line["error"] != nil) != (i == 1) {
				t.Fatalf("invalid response %s", raw)
			}
		}
		if err = in.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err = reader.ReadByte(); err != io.EOF {
			t.Fatal("extra output", err)
		}
		var exit *exec.ExitError
		if err = cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 6 {
			t.Fatal(err)
		}
	})
	for _, args := range [][]string{{"get", "--stdin", "--json"}, {"resolve", "human", "--stdin", "--jsonl"}, {"search", "--stdin", "--jsonl"}, {"get", "--jsonl", "--json", "9606"}} {
		if decode(run(2, args...))["error"].(object)["code"] != "USAGE" {
			t.Fatal(args)
		}
	}
	same := decode(run(0, "lca", "101", "9606", "100", "101", "--snapshot", pin, "--json"))
	if same["data"].(object)["taxid"] != 9606.0 || same["snapshot"] != pin || !reflect.DeepEqual(same["redirects"], []any{
		object{"from": 101.0, "to": 9606.0, "position": 1.0},
		object{"from": 100.0, "to": 9606.0, "position": 3.0},
		object{"from": 101.0, "to": 9606.0, "position": 4.0},
	}) {
		t.Fatal(same)
	}

	// Multi-input queries must preserve canonical IDs, operand order and redirects.
	comparison := decode(run(0, "compare", "101", "100", "--jsonl", "--fields", "relationship,distance"))
	if !reflect.DeepEqual(comparison["data"], object{"relationship": "same", "distance": 0.0}) ||
		!reflect.DeepEqual(comparison["redirects"], []any{
			object{"from": 101.0, "to": 9606.0, "position": 1.0}, object{"from": 100.0, "to": 9606.0, "position": 2.0},
		}) {
		t.Fatal(comparison)
	}
	if got := run(0, "compare", "1", "9606", "--fields", "relationship,up,down,lca_name", "--tsv"); got != "relationship\tup\tdown\tlca_name\nancestor\t0\t2\troot\n" {
		t.Fatal(got)
	}
	if got := run(0, "contains", "9606", "1"); got != "false\n" {
		t.Fatal(got)
	}
	if got := run(0, "contains", "9606", "9606", "--tsv"); got != "contains\ntrue\n" {
		t.Fatal(got)
	}
	if got := run(0, "distance", "1", "9606", "--tsv"); got != "distance\n2\n" {
		t.Fatal(got)
	}
	if got := run(0, "lca", "9606", "9605", "1", "--fields", "name", "--tsv"); got != "name\nroot\n" {
		t.Fatal(got)
	}
	path := decode(run(0, "path", "101", "1", "--limit", "1", "--offset", "1", "--fields", "taxid", "--snapshot", pin, "--json"))
	if !reflect.DeepEqual(path["data"], []any{object{"taxid": 9605.0}}) || path["page"].(object)["next_offset"] != 2.0 || path["redirects"] == nil || path["snapshot"] != pin {
		t.Fatal(path)
	}
	if got := run(0, "path", "9606", "1", "--count"); got != "3\n" {
		t.Fatal(got)
	}
	if got := run(0, "path", "1", "1", "--fields", "name", "--tsv"); got != "name\nroot\n" {
		t.Fatal(got)
	}
	for _, args := range [][]string{{"lca", "1"}, {"compare", "1", "1", "--fields", "name"}, {"path", "1", "1", "--count", "--limit", "2"}, {"contains", "1", "1", "1"}} {
		decode(run(2, append(args, "--json")...))
	}
	for _, tc := range []struct {
		id, code string
		status   int
	}{{"bad", "INVALID_TAXID", 2}, {"102", "DELETED_TAXID", 3}, {"999", "UNKNOWN_TAXID", 3}} {
		problem := decode(run(tc.status, "lca", "1", "9606", tc.id, "--json"))["error"].(object)
		if problem["code"] != tc.code || problem["details"].(object)["position"] != 3.0 {
			t.Fatal(problem)
		}
	}
	names := decode(run(0, "names", "101", "--limit", "1", "--fields", "name,name_class", "--jsonl"))
	if !reflect.DeepEqual(names["data"], []any{object{"name": "Homo sapiens", "name_class": "scientific name"}}) || names["page"].(object)["next_offset"] != 1.0 || names["redirect"] == nil {
		t.Fatal(names)
	}
	if got := run(0, "names", "9606", "--name-class", "common name", "--count"); got != "1\n" {
		t.Fatal(got)
	}
	if got := run(0, "names", "9606", "--name-class", "missing", "--fields", "name", "--tsv"); got != "name\n" {
		t.Fatal(got)
	}
	for id, status := range map[string]string{"101": "merged", "102": "deleted", "9606": "current", "999": "unknown"} {
		obj := decode(run(0, "validate", id, "--json"))
		v := obj["data"].(object)
		if v["status"] != status || (v["current_taxid"] == nil) != (status == "deleted" || status == "unknown") {
			t.Fatal(obj)
		}
		if id == "101" && (v["taxid"] != 101.0 || v["current_taxid"] != 9606.0 || obj["redirect"] == nil) {
			t.Fatal(obj)
		}
	}
	if got := run(0, "validate", "102", "--tsv"); got != "taxid\tstatus\tcurrent_taxid\n102\tdeleted\t\\N\n" {
		t.Fatal(got)
	}
	if got := run(0, "stats", "9605", "--fields", "subtree_size,descendant_count,species_count,height", "--tsv"); got != "subtree_size\tdescendant_count\tspecies_count\theight\n2\t1\t1\t1\n" {
		t.Fatal(got)
	}
	if got := run(0, "ranks", "1", "--count"); got != "3\n" {
		t.Fatal(got)
	}
	if got := run(0, "ranks", "1", "--offset", "1", "--limit", "1", "--json"); decode(got)["page"].(object)["next_offset"] != 2.0 {
		t.Fatal(got)
	}
	seeded := decode(run(0, "random", "--seed", "42", "--json"))
	if seeded["sample"].(object)["algorithm"] != "pcg-taxid-v1" || seeded["data"].(object)["taxid"] != 9606.0 {
		t.Fatal(seeded)
	}
	sample := decode(run(0, "random", "--rank", "species", "--json"))
	seed := sample["sample"].(object)["seed"].(string)
	replay := decode(run(0, "random", "--rank", "species", "--seed", seed, "--snapshot", pin, "--jsonl"))
	if !reflect.DeepEqual(sample, replay) || sample["data"].(object)["taxid"] != 9606.0 {
		t.Fatal(sample, replay)
	}
	if decode(run(3, "random", "--rank", "missing", "--json"))["error"].(object)["code"] != "NO_MATCH" {
		t.Fatal("missing rank")
	}
	for _, args := range [][]string{{"validate", "0"}, {"random", "--seed", "18446744073709551616"}, {"random", "--rank", ""}, {"stats", "1", "--fields", "bogus"}, {"ranks", "1", "--count", "--limit", "2"}, {"names", "1", "--name-class", ""}} {
		decode(run(2, append(args, "--json")...))
	}
	emptyList := decode(run(0, "db", "list", "--db", filepath.Join(dir, "empty-list"), "--json"))
	if emptyList["snapshot"] != nil || len(emptyList["data"].([]any)) != 0 {
		t.Fatal(emptyList)
	}
	nextArchive := filepath.Join(dir, "next.tar.gz")
	members["names.dmp"] = strings.Replace(members["names.dmp"], "Homo sapiens", "Updated name", 1)
	if err := testfixture.Archive(nextArchive, members); err != nil {
		t.Fatal(err)
	}
	if decode(run(4, "init", "--from", nextArchive, "--json"))["error"].(object)["code"] != "SNAPSHOT_CONFLICT" {
		t.Fatal("init replaced an active database")
	}
	updated := decode(run(0, "update", "--from", nextArchive, "--json"))
	next := updated["snapshot"].(string)
	if next == pin || !reflect.DeepEqual(updated, decode(run(0, "update", "--from", nextArchive, "--json"))) {
		t.Fatal(updated)
	}
	snapshots := decode(run(0, "db", "list", "--json"))
	if snapshots["snapshot"] != next || len(snapshots["data"].([]any)) != 2 {
		t.Fatal(snapshots)
	}
	for _, item := range snapshots["data"].([]any) {
		row := item.(object)
		if row["active"] != (row["snapshot"] == next) {
			t.Fatal(row)
		}
	}
	if got := decode(run(0, "get", "9606", "--json"))["data"].(object)["name"]; got != "Updated name" {
		t.Fatal(got)
	}
	if got := decode(run(0, "get", "9606", "--snapshot", pin, "--json"))["data"].(object)["name"]; got != "Homo sapiens" {
		t.Fatal(got)
	}
	verified := decode(run(0, "db", "verify", "--snapshot", pin, "--json"))
	if verified["snapshot"] != pin || verified["data"].(object)["valid"] != true || verified["data"].(object)["index_digest"] == nil {
		t.Fatal(verified)
	}
	decode(run(2, "db", "use", "invalid", "--json"))
	decode(run(4, "db", "use", "sha256:"+strings.Repeat("0", 64), "--json"))
	if decode(run(0, "db", "info", "--json"))["snapshot"] != next {
		t.Fatal("failed selection changed active snapshot")
	}
	if !reflect.DeepEqual(init, decode(run(0, "db", "use", pin, "--json"))) {
		t.Fatal("rollback failed")
	}
	for _, path := range []string{"update", "db list", "db verify", "db use"} {
		descriptor := decode(run(0, append(append([]string{"schema"}, strings.Fields(path)...), "--json")...))["data"].(object)
		if descriptor["success_schema"] == nil || len(descriptor["formats"].([]any)) != 2 {
			t.Fatal(descriptor)
		}
	}
	if err := os.Remove(filepath.Join(db, "active")); err != nil {
		t.Fatal(err)
	}
	if decode(run(4, "get", "1", "--json"))["error"].(object)["code"] != "DB_MISSING" {
		t.Fatal("missing DB")
	}
	decode(run(0, "get", "9606", "--snapshot", pin, "--json"))
	schema := decode(run(0, "schema", "get", "--json"))
	if schema["snapshot"] != nil || schema["data"].(object)["fields"].(object)["parent"] == nil {
		t.Fatal(schema)
	}
	for _, name := range []string{"search", "resolve"} {
		d := decode(run(0, "schema", name, "--json"))["data"].(object)
		if d["requires_db"] != true || d["fields"].(object)["matched_name"] == nil || d["success_schema"] == nil {
			t.Fatal(d)
		}
	}
	if decode(run(2, "search", "  ", "--json"))["error"].(object)["code"] != "INVALID_NAME" {
		t.Fatal("expected invalid name")
	}
	for _, name := range []string{"get", "resolve", "lineage", "version"} {
		d := decode(run(0, "schema", name, "--json"))["data"].(object)
		stream := name == "get" || name == "resolve"
		if d["supports_stdin"] != stream || (d["stdin"] != nil) != stream {
			t.Fatal(name, d)
		}
		if stream && d["stdin"].(object)["line_schema"] == nil {
			t.Fatal(name, d)
		}
		if (len(d["formats"].([]any)) == 4) != (name != "version") {
			t.Fatal(name, d)
		}
	}
	for _, cmd := range []string{"compare", "contains", "distance", "lca", "path"} {
		d := decode(run(0, "schema", cmd, "--json"))["data"].(object)
		if d["min_arguments"] != 2.0 || d["success_schema"] == nil || d["requires_db"] != true || d["supports_stdin"] != false {
			t.Fatal(d)
		}
	}
	for cmd, field := range map[string]string{"names": "unique_name", "validate": "current_taxid", "stats": "height", "ranks": "count", "random": "taxid"} {
		d := decode(run(0, "schema", cmd, "--json"))["data"].(object)
		if d["fields"].(object)[field] == nil || d["requires_db"] != true || d["success_schema"] == nil || len(d["formats"].([]any)) != 4 {
			t.Fatal(d)
		}
	}
	listing := decode(run(0, "commands", "--json"))
	var paths []string
	for _, item := range listing["data"].([]any) {
		var parts []string
		for _, part := range item.(object)["path"].([]any) {
			parts = append(parts, part.(string))
		}
		path := strings.Join(parts, " ")
		paths = append(paths, path)
		request := append([]string{"schema"}, parts...)
		desc := decode(run(0, append(request, "--json")...))["data"].(object)
		codes, ok := desc["error_codes"].([]any)
		if !ok || len(codes) == 0 || desc["success_schema"] == nil || desc["error_schema"] == nil {
			t.Fatalf("%s: incomplete discovery metadata", path)
		}
		if path == "commands" || path == "version" || path == "schema" {
			props := desc["success_schema"].(object)["properties"].(object)
			if props["snapshot"].(object)["type"] != "null" || desc["requires_db"] != false || !reflect.DeepEqual(codes, []any{"USAGE", "IO_ERROR"}) {
				t.Fatal(path, desc)
			}
			data := props["data"].(object)
			if path == "commands" {
				if data["type"] != "array" {
					t.Fatal(data)
				}
				data = data["items"].(object)
			}
			shape := data["properties"].(object)
			keys := map[string][]string{
				"commands": {"path", "formats", "summary"},
				"schema":   {"success_schema", "error_schema", "error_codes", "options", "arguments", "requires_db", "supports_stdin"},
				"version":  {"version", "schema_versions"},
			}
			for _, key := range keys[path] {
				if shape[key] == nil {
					t.Fatalf("%s missing %s", path, key)
				}
			}
		}
	}
	if strings.Join(paths, ",") != "children,commands,compare,contains,db info,db list,db use,db verify,descendants,distance,get,init,lca,lineage,names,parent,path,random,ranks,resolve,schema,search,serve,siblings,stats,subtree,tree,update,validate,version" {
		t.Fatal(paths)
	}

	if err := os.WriteFile(archive, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if decode(run(4, "init", "--from", archive, "--db", filepath.Join(dir, "empty"), "--json"))["error"].(object)["code"] != "INVALID_DUMP" {
		t.Fatal("expected invalid dump")
	}
}
