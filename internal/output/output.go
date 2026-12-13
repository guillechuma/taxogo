package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

type Object map[string]any

type field[T any] struct {
	name, kind string
	value      func(T) any
}

type Columns[T any] []field[T]

type Projection = Columns[taxonomy.Match]

var TaxonFields = Projection{
	{"taxid", "integer", func(t taxonomy.Match) any { return t.ID }},
	{"name", "string", func(t taxonomy.Match) any { return t.Name }},
	{"rank", "string", func(t taxonomy.Match) any { return t.Rank }},
	{"parent", "integer", func(t taxonomy.Match) any {
		if t.Parent == nil {
			return nil
		}
		return *t.Parent
	}},
	{"depth", "integer", func(t taxonomy.Match) any { return t.Depth }},
	{"child_count", "integer", func(t taxonomy.Match) any { return t.ChildCount }},
	{"is_leaf", "boolean", func(t taxonomy.Match) any { return t.ChildCount == 0 }},
}

const Defaults = "taxid,name,rank,parent"

const MatchDefaults = Defaults + ",matched_name,name_class,match_type"

var MatchFields = append(TaxonFields,
	field[taxonomy.Match]{"matched_name", "string", func(m taxonomy.Match) any { return m.Spelling }},
	field[taxonomy.Match]{"name_class", "string", func(m taxonomy.Match) any { return m.Class }},
	field[taxonomy.Match]{"match_type", "string", func(m taxonomy.Match) any { return m.Type }},
)

func (fields Columns[T]) Names() string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.name
	}
	return strings.Join(names, ",")
}

func (fields Columns[T]) Schema() Object {
	props := Object{}
	for _, f := range fields {
		props[f.name] = Object{"type": f.kind}
	}
	for _, key := range []string{"parent", "direct_parent", "current_taxid"} {
		if _, ok := props[key]; ok {
			props[key] = Object{"type": []string{"integer", "null"}}
		}
	}
	return props
}

func (fields Columns[T]) Select(csv string) (Columns[T], error) {
	var selected Columns[T]
	seen := map[string]bool{}
	for _, key := range strings.Split(csv, ",") {
		if seen[key] {
			return nil, fmt.Errorf("duplicate field %q", key)
		}
		for _, f := range fields {
			if key == f.name {
				selected = append(selected, f)
				seen[key] = true
				break
			}
		}
		if !seen[key] {
			return nil, fmt.Errorf("unknown field %q", key)
		}
	}
	return selected, nil
}

func (p Columns[T]) Record(t T) Object {
	row := Object{}
	for _, f := range p {
		row[f.name] = f.value(t)
	}
	return row
}

func (p Columns[T]) Text(w io.Writer, t T) error {
	var b strings.Builder
	for _, f := range p {
		v := f.value(t)
		if v == nil {
			v = "null"
		}
		fmt.Fprintf(&b, "%s\t%v\n", f.name, v)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func Envelope(snapshot string) Object {
	obj := Object{"schema_version": 1, "snapshot": nil}
	if snapshot != "" {
		obj["snapshot"] = snapshot
	}
	return obj
}

func JSON(w io.Writer, v any) error { return json.NewEncoder(w).Encode(v) }

// Page adds the same projected records and continuation metadata to any v1 envelope.
func Page[T any](obj Object, fields Columns[T], items []T, more bool, limit, offset int) {
	var next *int
	if more {
		n := offset + len(items)
		next = &n
	}
	rows := make([]Object, 0, len(items))
	for _, m := range items {
		rows = append(rows, fields.Record(m))
	}
	obj["data"] = rows
	obj["page"] = Object{"limit": limit, "offset": offset, "returned": len(rows), "next_offset": next}
}
