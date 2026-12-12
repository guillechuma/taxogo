package taxonomy

import (
	"context"
	"errors"
	"testing"
)

type tree map[ID]Taxon

func (r tree) Lookup(_ context.Context, id ID) (Taxon, error) {
	t, ok := r[id]
	if !ok {
		return Taxon{}, ErrUnknown
	}
	return t, nil
}

func TestLineage(t *testing.T) {
	root, middle := ID(1), ID(2)
	r := tree{1: {ID: 1}, 2: {ID: 2, Depth: 1, Parent: &root, Rank: "no rank"}}
	tip := Taxon{ID: 3, Parent: &middle, Depth: 2}
	chain, err := Lineage(t.Context(), r, tip)
	if err != nil || len(chain) != 3 || chain[0].ID != 1 || chain[1].Rank != "no rank" || chain[2].ID != 3 {
		t.Fatal(chain, err)
	}
	for _, bad := range []tree{
		{}, {2: {ID: 2, Depth: 1, Parent: &middle}}, {2: {ID: 2, Depth: 1}}, {2: {ID: 4, Depth: 1, Parent: &root}},
	} {
		if _, err := Lineage(t.Context(), bad, tip); !errors.Is(err, ErrHierarchy) {
			t.Fatal(bad, err)
		}
	}
}
