package importer

import (
	"bytes"
	"context"
	"crypto/md5"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDownloadAndUpdate(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	file := filepath.Join(dir, "dump.gz")
	if err := testfixture.Archive(file, testfixture.Members()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x  taxdump.tar.gz\n", md5.Sum(data))
	status, calls := 200, 0
	client := downloadClient()
	client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		var body io.Reader
		switch req.URL.String() {
		case archiveURL + ".md5":
			body = strings.NewReader(sum)
		case archiveURL:
			body = bytes.NewReader(data)
		default:
			t.Fatal(req.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(body)}, nil
	})
	pin, err := install(ctx, dir, "", false, client)
	if err != nil || calls != 2 {
		t.Fatal(pin, calls, err)
	}
	if again, err := install(ctx, dir, "", false, client); err != nil || again != pin || calls != 2 {
		t.Fatal(again, calls, err)
	}
	if again, err := install(ctx, dir, "", true, client); err != nil || again != pin || calls != 4 {
		t.Fatal(again, calls, err)
	}
	old, err := storage.Open(ctx, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if hash, err := old.Verify(ctx); err != nil || !storage.ValidSnapshot(hash) {
		t.Fatal(hash, err)
	}
	for _, failure := range []string{"status", "checksum", "malformed", "archive"} {
		status = 200
		want := ErrDownload
		switch failure {
		case "status":
			status = 503
		case "checksum":
			data = []byte("bad download")
		case "malformed":
			sum = "invalid"
		case "archive":
			sum = fmt.Sprintf("%x  taxdump.tar.gz", md5.Sum(data))
			want = ErrInvalid
		}
		if _, err := install(ctx, dir, "", true, client); !errors.Is(err, want) {
			t.Fatal(failure, err)
		}
		if active, err := storage.Active(dir); err != nil || active != pin {
			t.Fatal(active, err)
		}
	}
	m := testfixture.Members()
	m["names.dmp"] = strings.Replace(m["names.dmp"], "Homo sapiens", "Replacement", 1)
	if err = testfixture.Archive(file, m); err != nil {
		t.Fatal(err)
	}
	next, err := Update(ctx, dir, file)
	if err != nil || next == pin {
		t.Fatal(next, err)
	}
	if t1, err := old.Lookup(ctx, 9606); err != nil || t1.Name != "Homo sapiens" {
		t.Fatal(t1, err)
	}
	entries, err := storage.List(ctx, dir)
	if err != nil || len(entries) != 2 || entries[0].Active == entries[1].Active || entries[0].Snapshot >= entries[1].Snapshot {
		t.Fatal(entries, err)
	}
	if _, err = Use(ctx, dir, pin); err != nil {
		t.Fatal(err)
	}
	if active, err := storage.Active(dir); err != nil || active != pin {
		t.Fatal(active, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = Use(cancelled, dir, next); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".import-*")); len(matches) > 0 {
		t.Fatal(matches)
	}
}

func TestVerifyAndRejectCorruptSnapshot(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	file := filepath.Join(dir, "dump.gz")
	m := testfixture.Members()
	if err := testfixture.Archive(file, m); err != nil {
		t.Fatal(err)
	}
	pin, err := Install(ctx, dir, file)
	if err != nil {
		t.Fatal(err)
	}
	m["readme.txt"] = "new snapshot"
	if err = testfixture.Archive(file, m); err != nil {
		t.Fatal(err)
	}
	next, err := Update(ctx, dir, file)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "snapshots", strings.TrimPrefix(pin, "sha256:"), storage.Format, "index.sqlite")
	verify := func(want error) {
		t.Helper()
		idx, err := storage.Open(ctx, dir, pin)
		if err != nil {
			t.Fatal(err)
		}
		defer idx.Close()
		if _, err = idx.Verify(ctx); !errors.Is(err, want) {
			t.Fatal(err, want)
		}
		if want != nil {
			if _, err := Use(ctx, dir, pin); !errors.Is(err, want) {
				t.Fatal(err)
			}
			if active, err := storage.Active(dir); err != nil || active != next {
				t.Fatal(active, err)
			}
		}
	}
	if err = os.WriteFile(path+".sha256", []byte("wrong"), 0600); err != nil {
		t.Fatal(err)
	}
	verify(storage.ErrCorrupt)
	if err = os.Remove(path + ".sha256"); err != nil {
		t.Fatal(err)
	}
	verify(storage.ErrCorrupt)
	edit := func(query string) {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err = db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	edit("PRAGMA user_version=0")
	verify(nil)
	edit("UPDATE taxa SET depth=99 WHERE taxid=9606")
	verify(storage.ErrCorrupt)
}
