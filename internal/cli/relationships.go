package cli

import (
	"fmt"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

func (s *session) relationshipCommands() []*cobra.Command {
	commands := []*cobra.Command{
		{Use: "lca TAXID TAXID [TAXID...]", Short: "Find the deepest common ancestor of two or more taxa", Args: cobra.MinimumNArgs(2)},
		{Use: "path FROM TO", Short: "Walk between two taxa, including both endpoints", Args: cobra.ExactArgs(2)},
		{Use: "distance FROM TO", Short: "Count parent-child edges between two taxa", Args: cobra.ExactArgs(2)},
		{Use: "contains ANCESTOR TAXID", Short: "Test whether the first taxon contains the second, including itself", Args: cobra.ExactArgs(2)},
		{Use: "compare FROM TO", Short: "Summarize ancestry and distances from the first taxon to the second", Args: cobra.ExactArgs(2)},
	}
	for _, cmd := range commands {
		var opts taxonOptions
		cmd.Annotations = map[string]string{"relationship": "true"}
		switch cmd.Name() {
		case "path":
			cmd.Annotations["ordering"] = "from first input through the common ancestor to the second input"
			opts.bind(cmd)
			fallthrough
		case "lca":
			cmd.Flags().StringVar(&opts.fields, "fields", output.Defaults, "comma-separated taxon fields")
		case "compare":
			cmd.Flags().StringVar(&opts.fields, "fields", output.ComparisonDefaults, "comma-separated comparison fields")
		}
		cmd.RunE = func(c *cobra.Command, args []string) error { return s.relationship(c, args, opts) }
	}
	return commands
}

func (s *session) relationship(cmd *cobra.Command, args []string, o taxonOptions) error {
	var taxa output.Projection
	var summary output.Columns[taxonomy.Relationship]
	var err error
	if cmd.Name() == "path" {
		if err = o.validate(cmd); err != nil {
			return err
		}
	}
	switch cmd.Name() {
	case "path", "lca":
		taxa, err = output.TaxonFields.Select(o.fields)
	case "compare":
		summary, err = output.ComparisonFields.Select(o.fields)
	}
	if err != nil {
		return &failure{"INVALID_FIELD", 2, err}
	}
	ids := make([]taxonomy.ID, len(args))
	for i, arg := range args {
		ids[i], err = taxonomy.ParseID(arg)
		if err != nil {
			return operandFailure(i, err)
		}
	}
	ctx := cmd.Context()
	db, err := storage.Open(ctx, s.dir, s.pin)
	if err != nil {
		return operational(err)
	}
	defer db.Close()
	s.snapshot = db.Snapshot
	nodes := make([]taxonomy.Taxon, len(ids))
	for i, id := range ids {
		nodes[i], err = db.Lookup(ctx, id)
		if err != nil {
			return operandFailure(i, err)
		}
		if id != nodes[i].ID {
			s.redirects = append(s.redirects, output.Object{"position": i + 1, "from": id, "to": nodes[i].ID})
		}
	}
	if !s.json && !s.jsonl {
		for _, r := range s.redirects {
			fmt.Fprintf(cmd.ErrOrStderr(), "Input %v: TaxID %v merged into %v\n", r["position"], r["from"], r["to"])
		}
	}
	if cmd.Name() == "lca" {
		ancestor, err := taxonomy.LCA(ctx, db, nodes)
		if err != nil {
			return operational(err)
		}
		return single(s, cmd, taxa, taxonomy.Match{Taxon: ancestor})
	}
	rel, err := taxonomy.Compare(ctx, db, nodes[0], nodes[1])
	if err != nil {
		return operational(err)
	}
	switch cmd.Name() {
	case "compare":
		return single(s, cmd, summary, rel)
	case "path":
		return s.chainPage(cmd, taxa, o, rel.Path())
	case "distance":
		return s.scalarResult(cmd, rel.Distance())
	default:
		return s.scalarResult(cmd, rel.Contains())
	}
}

type inputError struct {
	position int
	err      error
}

func (e *inputError) Error() string { return fmt.Sprintf("input %d: %v", e.position, e.err) }
func (e *inputError) Unwrap() error { return e.err }

func operandFailure(index int, err error) error {
	f := operational(err)
	f.err = &inputError{index + 1, err}
	return f
}

func (s *session) scalarResult(cmd *cobra.Command, value any) error {
	text := fmt.Sprintln(value)
	if s.tsv {
		text = cmd.Name() + "\n" + text
	}
	return s.respond(cmd, output.Object{cmd.Name(): value}, text)
}
