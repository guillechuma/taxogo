package explorer_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/guillechuma/taxogo/internal/cli"
	"github.com/guillechuma/taxogo/internal/explorer"
	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

func TestPinnedBrowser(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	file := filepath.Join(dir, "fixture.gz")
	members := testfixture.Members()
	if err := testfixture.Archive(file, members); err != nil {
		t.Fatal(err)
	}
	pin, err := importer.Install(ctx, dir, file)
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(ctx, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := explorer.Server{Index: db, Start: 1, Assets: fstest.MapFS{"index.html": {Data: []byte("lab")}}}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	members["names.dmp"] = strings.ReplaceAll(members["names.dmp"], "Homo", "Other")
	if err = testfixture.Archive(file, members); err != nil {
		t.Fatal(err)
	}
	if _, err = importer.Update(ctx, dir, file); err != nil {
		t.Fatal(err)
	}
	client := http.Client{Timeout: 3 * time.Second}
	get := func(path string, code int, alter func(*http.Request)) string {
		t.Helper()
		req, err := http.NewRequest("GET", "http://"+ln.Addr().String()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Taxogo-Snapshot", pin)
		if alter != nil {
			alter(req)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != code || resp.Header.Get("Content-Security-Policy") == "" {
			t.Fatalf("%s: %v %d %s", path, err, resp.StatusCode, body)
		}
		return string(body)
	}
	if get("/", 200, nil) != "lab" {
		t.Fatal("missing asset")
	}
	const fields = " --fields taxid,name,rank,parent,depth,child_count,is_leaf"
	for path, command := range map[string]string{
		"subtree?ids=1,101,9606":                        "subtree 1 101 9606",
		"subtree?ids=1,101&simplify=true":               "subtree 1 101 --simplify",
		"subtree?ids=101":                               "subtree 101",
		"subtree?ids=1,101&simplify=true&format=bundle": "subtree 1 101 --simplify --bundle",
		"get?id=101":                                    "get 101" + fields,
		"lineage?id=9606&limit=2":                       "lineage 9606 --limit 2" + fields,
		"children?id=1":                                 "children 1" + fields,
		"search?q=Homo&limit=1":                         "search Homo --limit 1",
		"names?id=101&offset=1":                         "names 101 --offset 1",
		"tree?id=1&depth=1":                             "tree 1 --depth 1",
		"tree?id=101&format=newick":                     "tree 101 --newick",
		"compare?id=101&to=100":                         "compare 101 100",
		"path?id=101&to=101":                            "path 101 101" + fields,
		"compare?id=1&to=101":                           "compare 1 101",
		"path?id=101&to=1":                              "path 101 1" + fields,
	} {
		got := get("/api/"+path, 200, nil)
		args := append(strings.Fields(command), "--snapshot", pin, "--db", dir)
		if !strings.Contains(command, "--newick") && !strings.Contains(command, "--bundle") {
			args = append(args, "--json")
		}
		var out, diagnostics bytes.Buffer
		if code := cli.Run(ctx, args, nil, &out, &diagnostics); code != 0 || got != out.String() {
			t.Errorf("%s: %s vs %s (%s)", path, got, out.String(), diagnostics.String())
		}
	}
	for _, path := range []string{
		"subtree", "subtree?ids=1,,2", "subtree?ids=1&ids=2", "subtree?ids=1&simplify=false",
		"subtree?ids=1&format=json", "subtree?ids=" + strings.Repeat("1,", 1000) + "1",
		"update", "get?id=1&id=2", "tree?id=1&limit=1001", "search?q=", "get?id=01",
		"names?id=1&db=other", "children?id=1&offset=-1",
	} {
		get("/api/"+path, 400, nil)
	}
	for id, code := range map[string]string{"102": "DELETED_TAXID", "999": "UNKNOWN_TAXID"} {
		body := get("/api/subtree?ids=1,"+id, 404, nil)
		if !strings.Contains(body, "input 2") || !strings.Contains(body, code) || !strings.Contains(get("/api/get?id="+id, 404, nil), code) {
			t.Error(code)
		}
	}
	get("/api/session", 403, func(r *http.Request) { r.Host = "evil.example" })
	get("/api/session", 403, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") })
	get("/api/session", 409, func(r *http.Request) { r.Header.Del("X-Taxogo-Snapshot") })
	get("/api/session", 405, func(r *http.Request) { r.Method = "POST" })
	get("/index.sqlite", 404, nil)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server failed to stop")
	}
}
