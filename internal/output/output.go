package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

type Object map[string]any

type field struct {
	name, kind string
	value      func(taxonomy.Match) any
}

type Fields []field

var TaxonFields = Fields{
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
	field{"matched_name", "string", func(m taxonomy.Match) any { return m.Spelling }},
	field{"name_class", "string", func(m taxonomy.Match) any { return m.Class }},
	field{"match_type", "string", func(m taxonomy.Match) any { return m.Type }},
)

func (fields Fields) Schema() Object {
	props := Object{}
	for _, f := range fields {
		props[f.name] = Object{"type": f.kind}
	}
	props["parent"] = Object{"type": []string{"integer", "null"}}
	return props
}

type Projection []field

func (fields Fields) Select(csv string) (Projection, error) {
	var selected Projection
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

func (p Projection) Record(t taxonomy.Match) Object {
	row := Object{}
	for _, f := range p {
		row[f.name] = f.value(t)
	}
	return row
}

func (p Projection) Text(w io.Writer, t taxonomy.Match) error {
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
