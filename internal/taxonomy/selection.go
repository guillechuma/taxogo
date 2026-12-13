package taxonomy

import (
	"context"
	"errors"
	"fmt"
)

// MaxSelectionInputs bounds a connecting tree request before alias resolution.
const MaxSelectionInputs = 1000

var ErrEmptySelection = errors.New("select at least one TaxID")

// InputError identifies the first failing operand using the CLI's one-based positions.
type InputError struct {
	Position int
	Err      error
}

func (e *InputError) Error() string { return fmt.Sprintf("input %d: %v", e.Position, e.Err) }
func (e *InputError) Unwrap() error { return e.Err }

// Selection retains input order separately from distinct current taxa.
// Taxa appear in order of first occurrence, including selected ancestors.
type Selection struct {
	Taxa   []Taxon
	Inputs []SelectionInput
}

type SelectionInput struct {
	Requested ID
	Index     int // zero-based index in Selection.Taxa
}

// At returns the current taxon for the zero-based input position i.
func (s Selection) At(i int) Taxon { return s.Taxa[s.Inputs[i].Index] }

// Select resolves a nonempty collection against one snapshot-bound reader.
// Each requested ID costs at most one lookup. A failure discards the entire selection.
func Select(ctx context.Context, r Reader, ids []ID) (Selection, error) {
	if len(ids) == 0 {
		return Selection{}, ErrEmptySelection
	}
	if err := ctx.Err(); err != nil {
		return Selection{}, err
	}
	indices := make(map[ID]int)
	s := Selection{Inputs: make([]SelectionInput, len(ids))}
	for i, id := range ids {
		if err := ctx.Err(); err != nil {
			return Selection{}, err
		}
		if id <= 0 || id > MaxID {
			return Selection{}, &InputError{i + 1, ErrInvalid}
		}
		index, known := indices[id]
		if !known {
			t, err := r.Lookup(ctx, id)
			if ctx.Err() != nil {
				return Selection{}, ctx.Err()
			}
			if err != nil {
				return Selection{}, &InputError{i + 1, err}
			}
			if t.ID <= 0 || t.ID > MaxID {
				return Selection{}, &InputError{i + 1, ErrHierarchy}
			}
			index, known = indices[t.ID]
			if !known {
				index = len(s.Taxa)
				indices[t.ID] = index
				s.Taxa = append(s.Taxa, t)
			}
			indices[id] = index
		}
		s.Inputs[i] = SelectionInput{Requested: id, Index: index}
	}
	return s, nil
}
