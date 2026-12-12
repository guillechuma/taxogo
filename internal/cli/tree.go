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

func (s *session) treeCommand() *cobra.Command {
	var depth, limit int
	var newick bool
	var fields string
	cmd := &cobra.Command{Use: "tree TAXID", Short: "Show a bounded subtree including its root", Args: cobra.ExactArgs(1)}
	f := cmd.Flags()
	f.IntVar(&depth, "depth", 2, "maximum edges below the root (0–64, 0 shows only the root)")
	f.IntVar(&limit, "limit", 50, "total node budget including the root (1–1000)")
	f.BoolVar(&newick, "newick", false, "export annotated Newick instead of terminal text")
	f.StringVar(&fields, "fields", output.TreeFields.Names(), "comma-separated node fields for JSON, JSONL or TSV")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		machine := s.json || s.jsonl || s.tsv
		if newick && machine {
			return errors.New("--newick excludes --json, --jsonl and --tsv")
		}
		if f.Changed("fields") && !machine {
			return errors.New("--fields requires --json, --jsonl or --tsv")
		}
		if err := taxonomy.ValidateTreeBounds(depth, limit); err != nil {
			return err
		}
		p, err := output.TreeFields.Select(fields)
		if err != nil {
			return &failure{"INVALID_FIELD", 2, err}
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
		root, err := s.canonical(cmd, db, id)
		if err != nil {
			return err
		}
		tree, err := taxonomy.Subtree(ctx, db, root, depth, limit)
		if err != nil {
			return operational(err)
		}
		switch {
		case newick:
			return s.respond(cmd, nil, output.Newick(tree, s.snapshot))
		case s.tsv:
			if tree.Truncated {
				fmt.Fprintln(cmd.ErrOrStderr(), "Tree truncated. Include omitted_children to locate cutoffs.")
			}
			return writeTSV(cmd, p, slices.Collect(tree.Preorder()))
		case s.json || s.jsonl:
			nodes := make([]output.Object, 0, tree.Size)
			for node := range tree.Preorder() {
				nodes = append(nodes, p.Record(node))
			}
			return s.respond(cmd, output.Object{"root": root.ID, "depth": depth, "limit": limit, "truncated": tree.Truncated, "nodes": nodes}, "")
		default:
			return s.respond(cmd, nil, output.TerminalTree(tree))
		}
	}
	return cmd
}
