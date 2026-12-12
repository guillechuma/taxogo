package importer

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofrs/flock"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

func TestInstall(t *testing.T) {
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
	want := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	for range 2 {
		pin, err := Install(ctx, dir, file)
		if err != nil || pin != want {
			t.Fatal(pin, err)
		}
	}
	lock := flock.New(filepath.Join(dir, "writer.lock"))
	if err = lock.Lock(); err != nil {
		t.Fatal(err)
	}
	if _, err = Install(ctx, dir, file); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	lock.Unlock()
	if err = os.WriteFile(file, []byte("different"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Install(ctx, dir, file); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	db, err := storage.Open(ctx, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	info, err := db.Info(ctx)
	if err != nil || info.Current != 3 || info.Merged != 2 || info.Deleted != 1 || db.Snapshot != want {
		t.Fatal(info, err)
	}
	human, err := db.Lookup(ctx, 101)
	if err != nil || human.ID != 9606 || human.Depth != 2 {
		t.Fatal(human, err)
	}
}

func TestRejectInvalid(t *testing.T) {
	for label, edit := range map[string]func(map[string]string){
		"missing":   func(m map[string]string) { delete(m, "merged.dmp") },
		"unsafe":    func(m map[string]string) { m["../file"] = "bad" },
		"malformed": func(m map[string]string) { m["names.dmp"] += "bad\n" },
		"cycle": func(m map[string]string) {
			m["nodes.dmp"] = strings.Replace(m["nodes.dmp"], "9605\t|\t1\t", "9605\t|\t9606\t", 1)
		},
		"duplicate":      func(m map[string]string) { m["nodes.dmp"] += testfixture.Node("1", "1", "no rank") },
		"duplicate name": func(m map[string]string) { m["names.dmp"] += m["names.dmp"] },
		"missing name":   func(m map[string]string) { m["names.dmp"] = "" },
		"redirect cycle": func(m map[string]string) { m["merged.dmp"] = strings.ReplaceAll(m["merged.dmp"], "9606", "101") },
		"overlap":        func(m map[string]string) { m["delnodes.dmp"] = "101\t|\n" },
		"orphan":         func(m map[string]string) { m["names.dmp"] += "42\t|\talias\t|\t\t|\tsynonym\t|\n" },
	} {
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "dump.gz")
			m := testfixture.Members()
			edit(m)
			if err := testfixture.Archive(file, m); err != nil {
				t.Fatal(err)
			}
			if _, err := Install(t.Context(), dir, file); !errors.Is(err, ErrInvalid) {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, "active")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if matches, _ := filepath.Glob(filepath.Join(dir, ".import-*")); len(matches) > 0 {
				t.Fatal(matches)
			}
		})
	}
}
