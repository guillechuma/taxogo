package storage_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

func TestNames(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	file := filepath.Join(dir, "dump.gz")
	members := testfixture.Members()
	alias := func(id, name, class string) {
		members["names.dmp"] += id + "\t|\t" + name + "\t|\t\t|\t" + class + "\t|\n"
	}
	alias("9606", "Homo", "synonym")
	alias("9606", "HOMO", "common name")
	alias("9605", "Homo", "synonym")
	alias("1", "Homo root", "synonym")
	alias("1", "Café  %_Straße", "common name")
	if err := testfixture.Archive(file, members); err != nil {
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
	q := taxonomy.NameQuery{Key: "homo"}
	for i, id := range []taxonomy.ID{9605, 9606, 1} {
		page, err := db.Search(ctx, q, 1, i)
		if err != nil || len(page.Items) != 1 || page.Items[0].ID != id || page.More != (i < 2) {
			t.Fatal(i, page, err)
		}
		if i == 1 && (page.Items[0].Class != "common name" || page.Items[0].Type != "exact") {
			t.Fatal(page)
		}
	}
	n, err := db.CountNames(ctx, q)
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	for _, tc := range []struct {
		query taxonomy.NameQuery
		want  int64
	}{
		{taxonomy.NameQuery{Key: "homo", Exact: true}, 2},
		{taxonomy.NameQuery{Key: "homo", Class: "synonym"}, 3},
		{taxonomy.NameQuery{Key: "homo", Rank: "species"}, 1},
		{taxonomy.NameQuery{Key: "homo", Rank: "species", Class: "scientific name", Exact: true}, 0},
	} {
		if got, err := db.CountNames(ctx, tc.query); err != nil || got != tc.want {
			t.Fatalf("%+v: count=%d, want %d, err=%v", tc.query, got, tc.want, err)
		}
	}
	_, err = taxonomy.Resolve(ctx, db, q)
	var ambiguous *taxonomy.Ambiguous
	if !errors.As(err, &ambiguous) || len(ambiguous.Items) != 2 || ambiguous.More {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key, rank, class string
		id               taxonomy.ID
	}{
		{"Homo", "species", "", 9606},
		{"Homo", "", "scientific name", 9605},
		{"  CAFE\u0301\t%_STRASSE  ", "", "", 1},
	} {
		m, err := taxonomy.Resolve(ctx, db, taxonomy.NameQuery{Key: taxonomy.NormalizeName(tc.key), Rank: tc.rank, Class: tc.class})
		if err != nil || m.ID != tc.id {
			t.Fatal(m, err)
		}
	}
	for key, want := range map[string]int64{"café": 1, "café %_": 1, "café _": 0, "ho%": 0, "hom_": 0, "' OR 1=1": 0} {
		n, err := db.CountNames(ctx, taxonomy.NameQuery{Key: key})
		if err != nil || n != want {
			t.Fatal(key, n, err)
		}
	}
}
