package taxonomy

import (
	"context"
	"errors"
	"strconv"
)

type ID int64

const idBits = 53
const MaxID ID = 1<<idBits - 1

var (
	ErrInvalid = errors.New("expected a positive decimal TaxID without leading zeros")
	ErrUnknown = errors.New("TaxID absent from this snapshot")
	ErrDeleted = errors.New("TaxID was deleted")
)

func ParseID(s string) (ID, error) {
	n, err := strconv.ParseUint(s, 10, idBits)
	if err != nil || n == 0 || s[0] == '0' {
		return 0, ErrInvalid
	}
	return ID(n), nil
}

type Taxon struct {
	ID                ID
	Name, Rank        string
	Parent            *ID
	Depth, ChildCount int
}

// Reader returns the current record for both current and merged IDs.
// The caller can detect a redirect by comparing the result ID to the input.
type Reader interface {
	Lookup(context.Context, ID) (Taxon, error)
}
