package taxonomy

import (
	"context"
	"slices"
	"testing"
)

type childFunc func(context.Context, ID, int) ([]Taxon, error)

func (f childFunc) Children(ctx context.Context, id ID, n int) ([]Taxon, error) { return f(ctx, id, n) }

func TestSubtree(t *testing.T) {
	root := Taxon{ID: 1, ChildCount: 2}
	read := childFunc(func(_ context.Context, id ID, n int) ([]Taxon, error) {
		switch id {
		case 1:
			return []Taxon{{ID: 2, Parent: &id, Depth: 1, ChildCount: 50000}, {ID: 3, Parent: &id, Depth: 1, ChildCount: 1}}[:n], nil
		case 2:
			if n != 1 {
				t.Fatalf("requested %d children with one slot left", n)
			}
			return []Taxon{{ID: 4, Parent: &id, Depth: 2}}, nil
		default:
			t.Fatal("read beyond budget")
			return nil, nil
		}
	})
	for _, tc := range []struct {
		depth, limit int
		ids          []ID
		omitted      []int
	}{
		{0, 20, []ID{1}, []int{2}},
		{2, 1, []ID{1}, []int{2}},
		{1, 20, []ID{1, 2, 3}, []int{0, 50000, 1}},
		{2, 4, []ID{1, 2, 4, 3}, []int{0, 49999, 0, 1}},
	} {
		tree, err := Subtree(t.Context(), read, root, tc.depth, tc.limit)
		if err != nil || !tree.Truncated || tree.Size != len(tc.ids) {
			t.Fatal(tree, err)
		}
		var ids []ID
		var omitted []int
		for node := range tree.Preorder() {
			ids = append(ids, node.ID)
			omitted = append(omitted, node.Omitted())
		}
		if !slices.Equal(ids, tc.ids) || !slices.Equal(omitted, tc.omitted) {
			t.Fatal(ids, omitted)
		}
	}
}

func TestSubtreeRejectsBrokenEdges(t *testing.T) {
	id := ID(1)
	for _, children := range [][]Taxon{nil, {{ID: 2, Depth: 1}}, {{ID: 2, Parent: &id, Depth: 2}}, {{ID: 1, Parent: &id, Depth: 1}}} {
		read := childFunc(func(context.Context, ID, int) ([]Taxon, error) { return children, nil })
		if _, err := Subtree(t.Context(), read, Taxon{ID: id, ChildCount: 1}, 1, 2); err != ErrHierarchy {
			t.Fatal(children, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Subtree(ctx, nil, Taxon{ID: 1}, 1, 2); err != context.Canceled {
		t.Fatal(err)
	}
}
