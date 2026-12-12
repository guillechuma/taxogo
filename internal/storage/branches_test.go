package storage_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

func TestBranchPages(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	file := filepath.Join(dir, "dump.gz")
	m := testfixture.Members()
	// Children of the later parent have lower IDs, testing global level order.
	for _, n := range [][3]string{{"2", "1", "no rank"}, {"9", "2", "genus"}, {"3", "9605", "species"}, {"4", "9", "species"}, {"5", "3", "no rank"}} {
		m["nodes.dmp"] += testfixture.Node(n[0], n[1], n[2])
		m["names.dmp"] += fmt.Sprintf("%s\t|\tnode %s\t|\t\t|\tscientific name\t|\n", n[0], n[0])
	}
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
	for _, tc := range []struct {
		branch storage.Branch
		want   []taxonomy.ID
	}{
		{storage.Branch{Parent: 1}, []taxonomy.ID{2, 9605, 3, 9, 9606, 4, 5}},
		{storage.Branch{Parent: 1, Depth: 2}, []taxonomy.ID{2, 9605, 3, 9, 9606}},
		{storage.Branch{Parent: 9605}, []taxonomy.ID{3, 9606, 5}},
		{storage.Branch{Parent: 9606}, nil},
		{storage.Branch{Parent: 1, Rank: "species"}, []taxonomy.ID{3, 9606, 4}},
		{storage.Branch{Parent: 1, Rank: "species", Depth: 2}, []taxonomy.ID{3, 9606}},
		{storage.Branch{Parent: 1, Rank: "species", Depth: 1}, nil},
		{storage.Branch{Parent: 9605, Depth: 1, Exclude: 9606}, []taxonomy.ID{3}},
		{storage.Branch{Parent: 9605, Depth: 1}, []taxonomy.ID{3, 9606}},
	} {
		n, err := db.CountBranch(ctx, tc.branch)
		if err != nil || int(n) != len(tc.want) {
			t.Fatal(tc.branch, n, err)
		}
		var ids []taxonomy.ID
		for {
			rows, more, err := db.BranchPage(ctx, tc.branch, 2, len(ids))
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range rows {
				ids = append(ids, item.ID)
			}
			if !more {
				break
			}
			if len(rows) != 2 || len(ids) >= len(tc.want) {
				t.Fatal("unexpected continuation", ids)
			}
		}
		if !slices.Equal(ids, tc.want) {
			t.Fatalf("%+v: got %v want %v", tc.branch, ids, tc.want)
		}
	}
}
