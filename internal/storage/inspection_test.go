package storage_test

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

func TestInspection(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	file := filepath.Join(dir, "dump.gz")
	m := testfixture.Members()
	m["nodes.dmp"] += testfixture.Node("40", "9605", "species") + testfixture.Node("99", "40", "no rank")
	m["names.dmp"] += "40\t|\tOther\t|\t\t|\tscientific name\t|\n99\t|\tBelow\t|\t\t|\tscientific name\t|\n9606\t|\tAlias\t|\tUnique\t|\tsynonym\t|\n"
	if err := testfixture.Archive(file, m); err != nil {
		t.Fatal(err)
	}
	if _, err := importer.Install(ctx, dir, file); err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(ctx, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for id, state := range map[taxonomy.ID]string{9606: "current", 101: "merged", 102: "deleted", 999: "unknown"} {
		v, err := taxonomy.Validate(ctx, db, id)
		if err != nil || v.Status != state || v.Requested != id {
			t.Fatal(v, err)
		}
		if id == 101 || id == 9606 {
			if v.Current == nil || *v.Current != 9606 {
				t.Fatal(v)
			}
		} else if v.Current != nil {
			t.Fatal(v)
		}
	}
	names, more, err := db.Names(ctx, 9606, "", 2, 0)
	if err != nil || !more || len(names) != 2 || names[0].Spelling != "Homo sapiens" || names[1].Spelling != "human" {
		t.Fatal(names, more, err)
	}
	names, more, err = db.Names(ctx, 9606, "synonym", 1, 0)
	if err != nil || more || len(names) != 1 || names[0].Unique != "Unique" {
		t.Fatal(names, more, err)
	}
	for _, tc := range []struct {
		id                     taxonomy.ID
		total, leaves, species int64
		height                 int
	}{
		{1, 5, 2, 2, 3}, {9605, 4, 2, 2, 2}, {40, 2, 1, 1, 1}, {9606, 1, 1, 1, 0},
	} {
		node, err := db.Lookup(ctx, tc.id)
		if err != nil {
			t.Fatal(err)
		}
		st, err := db.Stats(ctx, node)
		if err != nil || st.Total != tc.total || st.Leaves != tc.leaves || st.Species != tc.species || st.Height != tc.height {
			t.Fatal(st, err)
		}
		var sum int64
		for i, r := range st.Ranks {
			sum += r.Count
			if i > 0 {
				prev := st.Ranks[i-1]
				if prev.Count < r.Count || prev.Count == r.Count && prev.Rank >= r.Rank {
					t.Fatal(st.Ranks)
				}
			}
		}
		if sum != st.Total {
			t.Fatal(st)
		}
	}
	if _, err = db.Random(ctx, "absent", 0); !errors.Is(err, taxonomy.ErrNoMatch) {
		t.Fatal(err)
	}
	seen := map[taxonomy.ID]bool{}
	for seed := range uint64(64) {
		node, err := db.Random(ctx, "species", seed)
		if err != nil || node.Rank != "species" {
			t.Fatal(node, err)
		}
		seen[node.ID] = true
		again, err := db.Random(ctx, "species", seed)
		if err != nil || node.ID != again.ID {
			t.Fatal(node, again, err)
		}
	}
	if !seen[40] || !seen[9606] {
		t.Fatal(seen)
	}
}

// Compare both sides of the optional acceleration path using the same
// synthetic, sparse set of IDs and a partial last block.
func TestCheckpointCompatibility(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	file := filepath.Join(dir, "dump.gz")
	m := testfixture.Members()
	var names, nodes strings.Builder
	for i := range 2300 {
		id := strconv.Itoa(20000 + 7*i)
		rank := "species"
		if i%3 == 0 {
			rank = "genus"
		}
		nodes.WriteString(testfixture.Node(id, "1", rank))
		fmt.Fprintf(&names, "%s\t|\tExample %s\t|\t\t|\tscientific name\t|\n", id, id)
	}
	m["names.dmp"] += names.String()
	m["nodes.dmp"] += nodes.String()
	if err := testfixture.Archive(file, m); err != nil {
		t.Fatal(err)
	}
	pin, err := importer.Install(ctx, dir, file)
	if err != nil {
		t.Fatal(err)
	}
	read := func() ([]taxonomy.ID, taxonomy.Stats) {
		db, err := storage.Open(ctx, dir, pin)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		root, err := db.Lookup(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		stats, err := db.Stats(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		var ids []taxonomy.ID
		for _, rank := range []string{"", "species", "genus"} {
			for seed := range uint64(20) {
				node, err := db.Random(ctx, rank, seed)
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, node.ID)
			}
		}
		return ids, stats
	}
	ids, stats := read()
	path := filepath.Join(dir, "snapshots", strings.TrimPrefix(pin, "sha256:"), storage.Format, "index.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = legacy.Exec("DROP TABLE checkpoints; DROP INDEX taxa_by_rank"); err != nil {
		t.Fatal(err)
	}
	if err = legacy.Close(); err != nil {
		t.Fatal(err)
	}
	oldIDs, oldStats := read()
	if !slices.Equal(ids, oldIDs) || !reflect.DeepEqual(stats, oldStats) {
		t.Fatal(ids, oldIDs, stats, oldStats)
	}
}
