package taxonomy

import (
	"errors"
	"slices"
	"testing"
)

func TestRelationships(t *testing.T) {
	ctx := t.Context()
	root, a, b := ID(1), ID(2), ID(3)
	r := tree{1: {ID: 1}, 2: {ID: 2, Parent: &root, Depth: 1}, 3: {ID: 3, Parent: &root, Depth: 1}, 4: {ID: 4, Parent: &a, Depth: 2}, 5: {ID: 5, Parent: &b, Depth: 2}}
	for _, tc := range []struct {
		from, to, ancestor ID
		kind               string
		path               []ID
	}{
		{4, 4, 4, "same", []ID{4}},
		{1, 4, 1, "ancestor", []ID{1, 2, 4}},
		{4, 2, 2, "descendant", []ID{4, 2}},
		{2, 3, 1, "sibling", []ID{2, 1, 3}},
		{4, 5, 1, "divergent", []ID{4, 2, 1, 3, 5}},
	} {
		rel, err := Compare(ctx, r, r[tc.from], r[tc.to])
		if err != nil || rel.LCA.ID != tc.ancestor || rel.Kind() != tc.kind || rel.Contains() != (tc.ancestor == tc.from) || rel.Distance() != len(tc.path)-1 {
			t.Fatal(tc, rel, err)
		}
		for range 2 {
			var ids []ID
			for _, node := range rel.Path() {
				ids = append(ids, node.ID)
			}
			if !slices.Equal(ids, tc.path) {
				t.Fatal(ids, tc.path)
			}
		}
		lca, err := LCA(ctx, r, []Taxon{r[tc.to], r[tc.from]})
		if err != nil || lca.ID != tc.ancestor {
			t.Fatal(lca, err)
		}
	}
	if lca, err := LCA(ctx, r, []Taxon{r[4], r[4], r[2], r[5]}); err != nil || lca.ID != 1 {
		t.Fatal(lca, err)
	}
	other := Taxon{ID: 99}
	if _, err := Compare(ctx, r, r[1], other); !errors.Is(err, ErrHierarchy) {
		t.Fatal(err)
	}
	if _, err := LCA(ctx, r, []Taxon{r[1], r[2], other}); !errors.Is(err, ErrHierarchy) {
		t.Fatal(err)
	}
}
