package output

import "github.com/guillechuma/taxogo/internal/taxonomy"

const ComparisonDefaults = "from_taxid,from_name,to_taxid,to_name,relationship,lca_taxid,lca_name,lca_rank,up,down,distance"

var ComparisonFields = Columns[taxonomy.Relationship]{
	{"from_taxid", "integer", func(r taxonomy.Relationship) any { return r.From.ID }},
	{"from_name", "string", func(r taxonomy.Relationship) any { return r.From.Name }},
	{"to_taxid", "integer", func(r taxonomy.Relationship) any { return r.To.ID }},
	{"to_name", "string", func(r taxonomy.Relationship) any { return r.To.Name }},
	{"relationship", "string", func(r taxonomy.Relationship) any { return r.Kind() }},
	{"lca_taxid", "integer", func(r taxonomy.Relationship) any { return r.LCA.ID }},
	{"lca_name", "string", func(r taxonomy.Relationship) any { return r.LCA.Name }},
	{"lca_rank", "string", func(r taxonomy.Relationship) any { return r.LCA.Rank }},
	{"up", "integer", func(r taxonomy.Relationship) any { return r.Up() }},
	{"down", "integer", func(r taxonomy.Relationship) any { return r.Down() }},
	{"distance", "integer", func(r taxonomy.Relationship) any { return r.Distance() }},
}

// Redirects preserves every historical operand, including repeated aliases.
func Redirects(selection taxonomy.Selection) []Object {
	var redirects []Object
	for i, input := range selection.Inputs {
		current := selection.At(i).ID
		if current != input.Requested {
			redirects = append(redirects, Object{"position": i + 1, "from": input.Requested, "to": current})
		}
	}
	return redirects
}
