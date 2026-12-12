package taxonomy

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

type lookupFunc func(context.Context, ID) (Taxon, error)

func (f lookupFunc) Lookup(ctx context.Context, id ID) (Taxon, error) { return f(ctx, id) }

func TestSelectPreservesInputIdentity(t *testing.T) {
	parent := ID(2)
	tip := Taxon{ID: 5, Parent: &parent, Depth: 2, Name: "shared"}
	ancestor := Taxon{ID: 2, Name: "shared", Rank: "no rank"}
	records := tree{5: tip, 12: tip, 13: tip, 2: ancestor, MaxID: {ID: MaxID}}
	var calls []ID
	r := lookupFunc(func(ctx context.Context, id ID) (Taxon, error) {
		calls = append(calls, id)
		return records.Lookup(ctx, id)
	})
	ids := []ID{12, 2, 5, 12, 13, MaxID, 2}
	got, err := Select(t.Context(), r, ids)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []ID{12, 2, 13, MaxID}) {
		t.Fatalf("lookups: %v", calls)
	}
	if !reflect.DeepEqual(got.Taxa, []Taxon{tip, ancestor, records[MaxID]}) {
		t.Fatal(got.Taxa)
	}
	if !slices.Equal(got.Inputs, []SelectionInput{{12, 0}, {2, 1}, {5, 0}, {12, 0}, {13, 0}, {MaxID, 2}, {2, 1}}) {
		t.Fatal(got.Inputs)
	}
	ids[0] = 1
	if got.Inputs[0].Requested != 12 || got.At(4).ID != 5 || got.At(6).ID != 2 {
		t.Fatal(got)
	}
}

func TestSelectAtomicFailure(t *testing.T) {
	for _, tc := range []struct {
		id   ID
		want error
	}{
		{0, ErrInvalid}, {-1, ErrInvalid}, {MaxID + 1, ErrInvalid}, {7, ErrUnknown}, {8, ErrDeleted}, {9, ErrHierarchy},
	} {
		r := lookupFunc(func(_ context.Context, id ID) (Taxon, error) {
			switch id {
			case 1:
				return Taxon{ID: 1}, nil
			case 7:
				return Taxon{}, ErrUnknown
			case 8:
				return Taxon{}, ErrDeleted
			case 9:
				return Taxon{}, nil
			default:
				t.Fatalf("unexpected lookup %d", id)
				return Taxon{}, nil
			}
		})
		got, err := Select(t.Context(), r, []ID{1, 1, tc.id, 10})
		var bad *InputError
		if !errors.As(err, &bad) || bad.Position != 3 || !errors.Is(err, tc.want) || got.Taxa != nil || got.Inputs != nil {
			t.Fatalf("id %d: %+v %v", tc.id, got, err)
		}
	}
	if _, err := Select(t.Context(), nil, nil); !errors.Is(err, ErrEmptySelection) {
		t.Fatal(err)
	}
}

func TestSelectCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	r := lookupFunc(func(context.Context, ID) (Taxon, error) { cancel(); return Taxon{ID: 1}, nil })
	if _, err := Select(ctx, r, []ID{1}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := Select(ctx, nil, []ID{1}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSelectionCommonAncestor(t *testing.T) {
	root := ID(1)
	records := tree{1: {ID: 1}, 2: {ID: 2, Parent: &root, Depth: 1}}
	records[20] = records[2]
	reads := 0
	r := lookupFunc(func(ctx context.Context, id ID) (Taxon, error) {
		if id == 1 {
			reads++
		}
		return records.Lookup(ctx, id)
	})
	for _, ids := range [][]ID{{2}, {20, 2, 20}} {
		reads = 0
		s, err := Select(t.Context(), r, ids)
		if err != nil {
			t.Fatal(err)
		}
		ancestor, err := s.CommonAncestor(t.Context(), r)
		if err != nil || ancestor.ID != 2 || reads != 1 {
			t.Fatal(ancestor, err, reads)
		}
	}
	delete(records, 1)
	s, err := Select(t.Context(), r, []ID{2, 20})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CommonAncestor(t.Context(), r); !errors.Is(err, ErrHierarchy) {
		t.Fatal(err)
	}
}
