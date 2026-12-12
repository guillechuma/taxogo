package taxonomy

import (
	"context"
	"errors"
)

type Name struct {
	ID                      ID
	Spelling, Class, Unique string
}

type Validation struct {
	Requested ID
	Status    string
	Current   *ID
}

// Validate treats every historical state as a result. Only operational
// failures prevent an answer about a syntactically valid identifier.
func Validate(ctx context.Context, r Reader, id ID) (Validation, error) {
	t, err := r.Lookup(ctx, id)
	v := Validation{Requested: id}
	switch {
	case errors.Is(err, ErrDeleted):
		v.Status = "deleted"
	case errors.Is(err, ErrUnknown):
		v.Status = "unknown"
	case err != nil:
		return Validation{}, err
	default:
		v.Current = &t.ID
		v.Status = "current"
		if t.ID != id {
			v.Status = "merged"
		}
	}
	return v, nil
}

type RankCount struct {
	Rank  string
	Count int64
}

type Stats struct {
	Root                   Taxon
	Total, Leaves, Species int64
	Height                 int
	Ranks                  []RankCount
}

var ErrNoMatch = errors.New("no current taxon matches the requested rank")
