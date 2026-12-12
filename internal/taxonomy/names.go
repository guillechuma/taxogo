package taxonomy

import (
	"context"
	"errors"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// NormalizeName must stay identical at import and query time.
func NormalizeName(s string) string {
	return strings.Join(strings.Fields(cases.Fold().String(norm.NFC.String(s))), " ")
}

type Match struct {
	Taxon
	Spelling, Class, Type string
}

type NameQuery struct {
	Key         string // Normalized, nonempty.
	Rank, Class string
	Exact       bool
}

type Matches struct {
	Items []Match
	More  bool
}

type Matcher interface {
	Search(context.Context, NameQuery, int, int) (Matches, error)
}

var ErrNameNotFound = errors.New("no exact name match in this snapshot")

type Ambiguous struct{ Matches }

func (*Ambiguous) Error() string {
	return "multiple taxa match this name; inspect search --exact or narrow the rank or name class"
}

func Resolve(ctx context.Context, reader Matcher, q NameQuery) (Match, error) {
	q.Exact = true
	result, err := reader.Search(ctx, q, 5, 0)
	if err != nil {
		return Match{}, err
	}
	switch len(result.Items) {
	case 0:
		return Match{}, ErrNameNotFound
	case 1:
		return result.Items[0], nil
	default:
		return Match{}, &Ambiguous{result}
	}
}
