package taxonomy

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func connectionFixture() tree {
	root, split, mid := ID(1), ID(2), ID(4)
	return tree{
		1: {ID: 1, ChildCount: 1},
		2: {ID: 2, Depth: 1, Parent: &root, ChildCount: 3},
		3: {ID: 3, Depth: 2, Parent: &split},
		4: {ID: 4, Depth: 2, Parent: &split, ChildCount: 2, Rank: "no rank"},
		5: {ID: 5, Depth: 3, Parent: &mid, ChildCount: 1},
		6: {ID: 6, Depth: 3, Parent: &mid},
		7: {ID: 7, Depth: 2, Parent: &split},
	}
}

func TestConnectingTree(t *testing.T) {
	r := connectionFixture()
	r[100] = r[5]
	ctx := t.Context()
	var previous Tree
	for _, ids := range [][]ID{{100, 3, 6, 5, 4}, {4, 3, 5, 6}} {
		s, err := Select(ctx, r, ids)
		if err != nil {
			t.Fatal(err)
		}
		var reads []ID
		reader := lookupFunc(func(ctx context.Context, id ID) (Taxon, error) {
			reads = append(reads, id)
			return r.Lookup(ctx, id)
		})
		got, err := s.ConnectingTree(ctx, reader, 5)
		if err != nil || got.Size != 5 || got.Truncated || !slices.Equal(reads, []ID{2, 1}) {
			t.Fatal(got, err, reads)
		}
		var order []ID
		for n := range got.Preorder() {
			order = append(order, n.ID)
			if n.Level != r[n.ID].Depth-1 || n.Selected != (n.ID != 2) || !reflect.DeepEqual(n.Taxon, r[n.ID]) {
				t.Fatal(n)
			}
		}
		if !slices.Equal(order, []ID{2, 3, 4, 5, 6}) {
			t.Fatal(order)
		}
		if previous.Root != nil && !reflect.DeepEqual(previous, got) {
			t.Fatal("order affected tree")
		}
		previous = got
		if partial, err := s.ConnectingTree(ctx, r, 4); !errors.Is(err, ErrConnectionLimit) || partial.Root != nil {
			t.Fatal(partial, err)
		}
	}
}

func TestConnectingTreeMatchesLineages(t *testing.T) {
	ctx := t.Context()
	r := connectionFixture()
	// Exhaust all nonempty subsets, including singletons and selected roots.
	for mask := 1; mask < 1<<len(r); mask++ {
		var ids []ID
		for i := range len(r) {
			if mask&(1<<i) != 0 {
				ids = append(ids, ID(i+1))
			}
		}
		s, err := Select(ctx, r, ids)
		if err != nil {
			t.Fatal(err)
		}
		lca, err := s.CommonAncestor(ctx, r)
		if err != nil {
			t.Fatal(err)
		}
		want := map[ID]bool{}
		for _, n := range s.Taxa {
			chain, err := Lineage(ctx, r, n)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range chain[lca.Depth:] {
				want[v.ID] = true
			}
		}
		got, err := s.ConnectingTree(ctx, r, len(want))
		if err != nil || got.Root.ID != lca.ID || got.Size != len(want) {
			t.Fatal(ids, got, err)
		}
		for n := range got.Preorder() {
			if !want[n.ID] || n.Selected != slices.Contains(ids, n.ID) {
				t.Fatal(ids, n)
			}
			for _, child := range n.Children {
				if *child.Parent != n.ID || child.Level != n.Level+1 {
					t.Fatal(n, child)
				}
			}
			delete(want, n.ID)
		}
		checkSimplification(t, got)
		if len(want) != 0 {
			t.Fatal(ids, want)
		}
	}
}

func TestConnectingTreeFailures(t *testing.T) {
	ctx := t.Context()
	r := connectionFixture()
	s, _ := Select(ctx, r, []ID{3, 5})
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.ConnectingTree(canceled, r, 8); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, limit := range []int{0, MaxTreeNodes + 1} {
		if _, err := s.ConnectingTree(ctx, r, limit); !errors.Is(err, ErrTreeBounds) {
			t.Fatal(err)
		}
	}
	if _, err := (Selection{}).ConnectingTree(ctx, r, 8); !errors.Is(err, ErrEmptySelection) {
		t.Fatal(err)
	}
	for _, bad := range []ID{1, 2, 4} {
		broken := connectionFixture()
		delete(broken, bad)
		if _, err := s.ConnectingTree(ctx, broken, 8); !errors.Is(err, ErrHierarchy) {
			t.Fatal(bad, err)
		}
	}
	r[9] = Taxon{ID: 9}
	disconnected, _ := Select(ctx, r, []ID{1, 9})
	if _, err := disconnected.ConnectingTree(ctx, r, 8); !errors.Is(err, ErrHierarchy) {
		t.Fatal(err)
	}
}

func checkSimplification(t *testing.T, full Tree) {
	t.Helper()
	view := full.Simplify()
	if !view.Simplified || view.Truncated || !reflect.DeepEqual(view.Simplify(), view) {
		t.Fatal("invalid or unstable simplified view")
	}
	var expanded, original []Taxon
	visible := 0
	for n := range view.Preorder() {
		visible++
		expanded = append(expanded, n.Collapsed...)
		expanded = append(expanded, n.Taxon)
		if n == view.Root {
			if n.ID != full.Root.ID || n.Level != 0 || n.ViewParent() != nil || len(n.Collapsed) != 0 {
				t.Fatal("root changed", n)
			}
		} else if !n.Selected && len(n.Children) == 1 {
			t.Fatal("retained unary connector", n)
		}
		for _, c := range n.Children {
			if *c.ViewParent() != n.ID || c.Level != n.Level+1 || c.Depth-n.Depth != len(c.Collapsed)+1 {
				t.Fatal("bad edge", n, c)
			}
		}
	}
	var want, got, selected, marked []ID
	for n := range full.Preorder() {
		original = append(original, n.Taxon)
		if n.Selected {
			selected = append(selected, n.ID)
		}
		if n.Selected || n == full.Root || len(n.Children) != 1 {
			want = append(want, n.ID)
		}
	}
	for n := range view.Preorder() {
		got = append(got, n.ID)
		if n.Selected {
			marked = append(marked, n.ID)
		}
	}
	if !slices.Equal(selected, marked) || !slices.Equal(want, got) || !reflect.DeepEqual(original, expanded) || visible != view.Size || len(original) != full.Size {
		t.Fatal("lost taxa or changed branch order", want, got, original, expanded)
	}
}
