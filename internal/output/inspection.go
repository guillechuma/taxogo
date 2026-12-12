package output

import "github.com/guillechuma/taxogo/internal/taxonomy"

var NameFields = Columns[taxonomy.Name]{
	{"taxid", "integer", func(n taxonomy.Name) any { return n.ID }},
	{"name", "string", func(n taxonomy.Name) any { return n.Spelling }},
	{"name_class", "string", func(n taxonomy.Name) any { return n.Class }},
	{"unique_name", "string", func(n taxonomy.Name) any { return n.Unique }},
}

var ValidationFields = Columns[taxonomy.Validation]{
	{"taxid", "integer", func(v taxonomy.Validation) any { return v.Requested }},
	{"status", "string", func(v taxonomy.Validation) any { return v.Status }},
	{"current_taxid", "integer", func(v taxonomy.Validation) any {
		if v.Current == nil {
			return nil
		}
		return *v.Current
	}},
}

var StatsFields = Columns[taxonomy.Stats]{
	{"taxid", "integer", func(s taxonomy.Stats) any { return s.Root.ID }},
	{"name", "string", func(s taxonomy.Stats) any { return s.Root.Name }},
	{"rank", "string", func(s taxonomy.Stats) any { return s.Root.Rank }},
	{"child_count", "integer", func(s taxonomy.Stats) any { return s.Root.ChildCount }},
	{"subtree_size", "integer", func(s taxonomy.Stats) any { return s.Total }},
	{"descendant_count", "integer", func(s taxonomy.Stats) any { return s.Total - 1 }},
	{"leaf_count", "integer", func(s taxonomy.Stats) any { return s.Leaves }},
	{"species_count", "integer", func(s taxonomy.Stats) any { return s.Species }},
	{"rank_count", "integer", func(s taxonomy.Stats) any { return len(s.Ranks) }},
	{"height", "integer", func(s taxonomy.Stats) any { return s.Height }},
}

var RankFields = Columns[taxonomy.RankCount]{
	{"rank", "string", func(r taxonomy.RankCount) any { return r.Rank }},
	{"count", "integer", func(r taxonomy.RankCount) any { return r.Count }},
}
