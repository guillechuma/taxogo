package taxonomy

import (
	"context"
	"errors"
	"slices"
)

// Relationship keeps the two root-first suffixes below the common ancestor.
// Their lengths are the edge counts on the way up and down the path.
type Relationship struct {
	From, To, LCA Taxon
	left, right   []Taxon
}

func (r Relationship) Up() int        { return len(r.left) }
func (r Relationship) Down() int      { return len(r.right) }
func (r Relationship) Distance() int  { return r.Up() + r.Down() }
func (r Relationship) Contains() bool { return r.From.ID == r.LCA.ID }

func (r Relationship) Kind() string {
	switch {
	case r.From.ID == r.To.ID:
		return "same"
	case r.Contains():
		return "ancestor"
	case r.To.ID == r.LCA.ID:
		return "descendant"
	case r.Up() == 1 && r.Down() == 1:
		return "sibling"
	default:
		return "divergent"
	}
}

func (r Relationship) Path() []Taxon {
	path := make([]Taxon, 0, r.Distance()+1)
	path = append(path, r.left...)
	slices.Reverse(path)
	path = append(path, r.LCA)
	return append(path, r.right...)
}

// sharedPrefix rejects disconnected lineages, which cannot occur in a valid snapshot.
func sharedPrefix(a, b []Taxon) (int, error) {
	n := 0
	for n < len(a) && n < len(b) && a[n].ID == b[n].ID {
		n++
	}
	if n == 0 {
		return 0, ErrHierarchy
	}
	return n, nil
}

func Compare(ctx context.Context, r Reader, from, to Taxon) (Relationship, error) {
	a, err := Lineage(ctx, r, from)
	if err != nil {
		return Relationship{}, err
	}
	b, err := Lineage(ctx, r, to)
	if err != nil {
		return Relationship{}, err
	}
	n, err := sharedPrefix(a, b)
	if err != nil {
		return Relationship{}, err
	}
	return Relationship{From: from, To: to, LCA: a[n-1], left: a[n:], right: b[n:]}, nil
}

// LCA intersects root-first lineages incrementally, retaining only the shared prefix.
func LCA(ctx context.Context, r Reader, nodes []Taxon) (Taxon, error) {
	if len(nodes) < 2 {
		return Taxon{}, errors.New("LCA requires at least two taxa")
	}
	return commonAncestor(ctx, r, nodes)
}

// CommonAncestor validates one lineage per distinct selected taxon, even
// when all inputs name the same record.
func (s Selection) CommonAncestor(ctx context.Context, r Reader) (Taxon, error) {
	if len(s.Taxa) == 0 {
		return Taxon{}, ErrEmptySelection
	}
	return commonAncestor(ctx, r, s.Taxa)
}

func commonAncestor(ctx context.Context, r Reader, nodes []Taxon) (Taxon, error) {
	prefix, err := Lineage(ctx, r, nodes[0])
	if err != nil {
		return Taxon{}, err
	}
	for _, t := range nodes[1:] {
		chain, err := Lineage(ctx, r, t)
		if err != nil {
			return Taxon{}, err
		}
		n, err := sharedPrefix(prefix, chain)
		if err != nil {
			return Taxon{}, err
		}
		prefix = prefix[:n]
	}
	return prefix[len(prefix)-1], nil
}
