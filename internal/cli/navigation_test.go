package cli_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/guillechuma/taxogo/internal/cli"
	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

func TestNavigation(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "fixture.gz")
	members := testfixture.Members()
	members["nodes.dmp"] += testfixture.Node("200", "9605", "no rank") + testfixture.Node("201", "200", "species")
	members["names.dmp"] += "200\t|\tgroup\t|\t\t|\tscientific name\t|\n201\t|\tother\t|\t\t|\tscientific name\t|\n"
	if err := testfixture.Archive(file, members); err != nil {
		t.Fatal(err)
	}
	pin, err := importer.Install(t.Context(), dir, file)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TAXOGO_DB", dir)
	type response struct {
		Snapshot string
		Data     json.RawMessage
		Redirect *struct{ From, To taxonomy.ID }
		Page     *struct {
			Returned int
			Next     *int `json:"next_offset"`
		}
		Error struct{ Code string }
	}
	run := func(code int, args ...string) response {
		t.Helper()
		var out, stderr bytes.Buffer
		status := cli.Run(t.Context(), append(args, "--json"), nil, &out, &stderr)
		if status != code || (code == 0 && stderr.Len() != 0) || (code != 0 && out.Len() != 0) {
			t.Fatalf("%v: status %d, stdout %s, stderr %s", args, status, out.String(), stderr.String())
		}
		var r response
		if err := json.Unmarshal([]byte(out.String()+stderr.String()), &r); err != nil {
			t.Fatal(err)
		}
		if code == 0 && r.Snapshot != pin {
			t.Fatal("wrong snapshot", r)
		}
		return r
	}
	for _, tc := range []struct {
		args []string
		want []taxonomy.ID
		more bool
	}{
		{[]string{"lineage", "201"}, []taxonomy.ID{1, 9605, 200, 201}, false},
		{[]string{"lineage", "201", "--rank", "no rank", "--limit", "1"}, []taxonomy.ID{1}, true},
		{[]string{"lineage", "201", "--rank", "no rank", "--offset", "1"}, []taxonomy.ID{200}, false},
		{[]string{"lineage", "1"}, []taxonomy.ID{1}, false},
		{[]string{"lineage", "101", "--offset", "1000"}, nil, false},
		{[]string{"siblings", "101"}, []taxonomy.ID{200}, false},
		{[]string{"siblings", "1"}, nil, false},
		{[]string{"children", "9605", "--rank", "species"}, []taxonomy.ID{9606}, false},
		{[]string{"children", "101"}, nil, false},
		{[]string{"descendants", "9605", "--depth", "1"}, []taxonomy.ID{200, 9606}, false},
		{[]string{"descendants", "9605", "--rank", "species"}, []taxonomy.ID{9606, 201}, false},
		{[]string{"descendants", "9605", "--limit", "1", "--offset", "1", "--snapshot", pin}, []taxonomy.ID{9606}, true},
	} {
		r := run(0, append(tc.args, "--fields", "taxid")...)
		var rows []map[string]taxonomy.ID
		if err := json.Unmarshal(r.Data, &rows); err != nil || rows == nil {
			t.Fatal(tc.args, string(r.Data), err)
		}
		var ids []taxonomy.ID
		for _, row := range rows {
			if len(row) != 1 {
				t.Fatal(row)
			}
			ids = append(ids, row["taxid"])
		}
		if !slices.Equal(ids, tc.want) || r.Page == nil || r.Page.Returned != len(ids) || (r.Page.Next != nil) != tc.more {
			t.Fatal(tc.args, ids, r.Page)
		}
		if tc.args[1] == "101" && (r.Redirect == nil || r.Redirect.From != 101 || r.Redirect.To != 9606) {
			t.Fatal(tc.args, r.Redirect)
		}
	}
	if r := run(0, "parent", "101", "--fields", "taxid"); string(r.Data) != `{"taxid":9605}` || r.Redirect == nil || r.Redirect.To != 9606 {
		t.Fatal(r)
	}
	if r := run(0, "parent", "1"); string(r.Data) != "null" {
		t.Fatal(r)
	}
	if r := run(0, "descendants", "1", "--count"); string(r.Data) != `{"count":4}` {
		t.Fatal(r)
	}
	if r := run(0, "children", "9605", "--count"); string(r.Data) != `{"count":2}` {
		t.Fatal(r)
	}
	for _, cmd := range []string{"lineage", "children", "siblings", "descendants"} {
		r := run(0, cmd, "101", "--count")
		if r.Page != nil || r.Redirect == nil || r.Redirect.To != 9606 {
			t.Fatal(cmd, r)
		}
		if r := run(2, cmd, "1", "--count", "--limit", "1"); r.Error.Code != "USAGE" {
			t.Fatal(r)
		}
	}
	if r := run(0, "descendants", "9605", "--rank", "species", "--depth", "1", "--count"); string(r.Data) != `{"count":1}` {
		t.Fatal(r)
	}
	if r := run(2, "descendants", "1", "--depth", "-1"); r.Error.Code != "USAGE" {
		t.Fatal(r)
	}
	if r := run(3, "lineage", "102"); r.Error.Code != "DELETED_TAXID" {
		t.Fatal(r)
	}
	if r := run(3, "children", "999"); r.Error.Code != "UNKNOWN_TAXID" {
		t.Fatal(r)
	}
}
