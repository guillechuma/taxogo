package taxonomy

import (
	"context"
	"errors"
	"slices"
)

var ErrHierarchy = errors.New("inconsistent taxonomy hierarchy; rebuild the snapshot")

// Parent follows an internal edge, which must reference a current ID exactly
// one level closer to the root. Decreasing depth also rules out cycles.
func Parent(ctx context.Context, r Reader, child Taxon) (*Taxon, error) {
	if child.Parent == nil {
		if child.Depth != 0 {
			return nil, ErrHierarchy
		}
		return nil, nil
	}
	p, err := r.Lookup(ctx, *child.Parent)
	if errors.Is(err, ErrDeleted) || errors.Is(err, ErrUnknown) {
		return nil, ErrHierarchy
	}
	if err != nil {
		return nil, err
	}
	if p.ID != *child.Parent || p.Depth < 0 || p.Depth != child.Depth-1 {
		return nil, ErrHierarchy
	}
	return &p, nil
}

// Lineage includes the root, intermediate unranked nodes and the input.
func Lineage(ctx context.Context, r Reader, t Taxon) ([]Taxon, error) {
	chain := []Taxon{t}
	for {
		p, err := Parent(ctx, r, t)
		if err != nil {
			return nil, err
		}
		if p == nil {
			break
		}
		chain = append(chain, *p)
		t = *p
	}
	slices.Reverse(chain)
	return chain, nil
}
