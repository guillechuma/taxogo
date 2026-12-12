package cli

import (
	"errors"
	"fmt"
	"slices"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

type taxonSpec struct {
	name, summary, ordering string
}

var navigation = []taxonSpec{
	{"get", "Look up a current or merged TaxID", ""},
	{"parent", "Get the immediate parent, or null for the root", ""},
	{"lineage", "Walk from the root to this taxon, including both", "root to input"},
	{"children", "List direct children", "numeric TaxID"},
	{"siblings", "List other children of the same parent", "numeric TaxID"},
	{"descendants", "Walk all generations below this taxon", "depth, then numeric TaxID"},
}

type taxonOptions struct {
	pageOptions
	fields, rank string
	depth        int
}

func (s *session) taxonCommand(spec taxonSpec) *cobra.Command {
	var opts taxonOptions
	cmd := &cobra.Command{Use: spec.name + " TAXID", Short: spec.summary, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.taxon(cmd, args, opts)
		}}
	f := cmd.Flags()
	f.StringVar(&opts.fields, "fields", output.Defaults, "comma-separated taxon fields")
	if spec.ordering != "" {
		cmd.Annotations = map[string]string{"ordering": spec.ordering}
		opts.bind(cmd)
		f.StringVar(&opts.rank, "rank", "", "show only this rank without pruning traversal")
	}
	if spec.name == "descendants" {
		f.IntVar(&opts.depth, "depth", 0, "maximum generations below the input (0 for all)")
	}
	return cmd
}

func (s *session) taxon(cmd *cobra.Command, args []string, o taxonOptions) error {
	if cmd.Annotations["ordering"] != "" {
		if err := o.validate(cmd); err != nil {
			return err
		}
		if cmd.Flags().Changed("rank") && o.rank == "" {
			return errors.New("rank cannot be empty")
		}
		if o.depth < 0 {
			return errors.New("depth must be nonnegative")
		}
	}
	p, err := output.TaxonFields.Select(o.fields)
	if err != nil {
		return &failure{"INVALID_FIELD", 2, err}
	}
	if s.stdin {
		return s.batch(cmd, p, taxonomy.NameQuery{})
	}
	id, err := taxonomy.ParseID(args[0])
	if err != nil {
		return operational(err)
	}
	ctx := cmd.Context()
	db, err := storage.Open(ctx, s.dir, s.pin)
	if err != nil {
		return operational(err)
	}
	defer db.Close()
	s.snapshot = db.Snapshot
	t, err := db.Lookup(ctx, id)
	if err != nil {
		return operational(err)
	}
	if id != t.ID {
		s.redirect = output.Object{"from": id, "to": t.ID}
		if !s.json && !s.jsonl {
			fmt.Fprintf(cmd.ErrOrStderr(), "TaxID %d merged into %d\n", id, t.ID)
		}
	}
	switch cmd.Name() {
	case "get", "parent":
		if cmd.Name() == "parent" {
			parent, err := taxonomy.Parent(ctx, db, t)
			if err != nil {
				return operational(err)
			}
			if parent == nil {
				if s.tsv {
					return writeTSV(cmd, p, nil)
				}
				return s.respond(cmd, nil, "null\n")
			}
			t = *parent
		}
		return single(s, cmd, p, taxonomy.Match{Taxon: t})
	case "lineage":
		chain, err := taxonomy.Lineage(ctx, db, t)
		if err != nil {
			return operational(err)
		}
		if o.rank != "" {
			chain = slices.DeleteFunc(chain, func(t taxonomy.Taxon) bool { return t.Rank != o.rank })
		}
		return s.chainPage(cmd, p, o, chain)
	}
	return s.branch(cmd, db, t, p, o)
}

func (s *session) branch(cmd *cobra.Command, db *storage.Index, t taxonomy.Taxon, p output.Projection, o taxonOptions) error {
	ctx := cmd.Context()
	branch := storage.Branch{Parent: t.ID, Depth: 1, Rank: o.rank}
	switch cmd.Name() {
	case "siblings":
		if t.Parent == nil {
			if o.count {
				return s.count(cmd, 0)
			}
			return s.taxonPage(cmd, p, o, nil, false)
		}
		branch.Parent = *t.Parent
		branch.Exclude = t.ID
	case "descendants":
		branch.Depth = o.depth
	}
	if o.count {
		// Import records both direct child counts and the total size of the tree.
		if o.rank == "" {
			if branch.Depth == 1 && branch.Exclude == 0 {
				return s.count(cmd, int64(t.ChildCount))
			}
			if branch.Depth == 0 && t.Parent == nil {
				info, err := db.Info(ctx)
				if err != nil {
					return operational(err)
				}
				return s.count(cmd, info.Current-1)
			}
		}
		n, err := db.CountBranch(ctx, branch)
		if err != nil {
			return operational(err)
		}
		return s.count(cmd, n)
	}
	items, more, err := db.BranchPage(ctx, branch, o.limit, o.offset)
	if err != nil {
		return operational(err)
	}
	return s.taxonPage(cmd, p, o, items, more)
}

func (s *session) taxonPage(cmd *cobra.Command, p output.Projection, o taxonOptions, items []taxonomy.Taxon, more bool) error {
	result := taxonomy.Matches{Items: make([]taxonomy.Match, len(items)), More: more}
	for i, item := range items {
		result.Items[i].Taxon = item
	}
	return s.page(cmd, p, result, o.limit, o.offset)
}

func (s *session) chainPage(cmd *cobra.Command, p output.Projection, o taxonOptions, chain []taxonomy.Taxon) error {
	if o.count {
		return s.count(cmd, int64(len(chain)))
	}
	chain = chain[min(o.offset, len(chain)):]
	return s.taxonPage(cmd, p, o, chain[:min(o.limit, len(chain))], len(chain) > o.limit)
}
