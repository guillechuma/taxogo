package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

const maxSelectionInputs = taxonomy.MaxSelectionInputs

func (s *session) treeCommand(connect bool) *cobra.Command {
	var depth, limit int
	var newick, portable, bundle, stdin, simplify bool
	var fields string
	cmd := &cobra.Command{Use: "tree TAXID", Short: "Show a bounded subtree including its root", Args: cobra.ExactArgs(1)}
	f := cmd.Flags()
	columns := output.TreeFields
	if connect {
		cmd.Use = "subtree TAXID [TAXID...]"
		cmd.Short = "Connect selected taxa at their lowest common ancestor (* marks selections)"
		cmd.Example = "  taxogo subtree 9606 9598 10090 --simplify --json\n  taxogo subtree --stdin --newick < taxids.txt"
		cmd.Args = func(c *cobra.Command, args []string) error {
			if stdin {
				return cobra.NoArgs(c, args)
			}
			return cobra.RangeArgs(1, maxSelectionInputs)(c, args)
		}
		columns = output.ConnectionFields
		f.BoolVar(&simplify, "simplify", false, "collapse unselected single-child paths after applying the limit, include collapsed_taxids by default")
		f.BoolVar(&stdin, "stdin", false, "read one selection of 1–1000 TaxIDs, one per line, instead of arguments")
		f.IntVar(&limit, "limit", taxonomy.MaxTreeNodes, "maximum total nodes (1–1000), fail if exceeded")
	} else {
		f.IntVar(&depth, "depth", 2, "maximum edges below the root (0–64, 0 shows only the root)")
		f.IntVar(&limit, "limit", 50, "total node budget including the root (1–1000)")
	}
	f.BoolVar(&newick, "newick", false, "export annotated Newick instead of terminal text")
	f.BoolVar(&portable, "portable", false, "use taxid-prefixed labels without comments (requires --newick)")
	f.BoolVar(&bundle, "bundle", false, "write a ZIP of JSON, TSV and both Newick forms to stdout")
	f.StringVar(&fields, "fields", columns.Names(), "comma-separated node fields for JSON, JSONL or TSV")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		machine := s.json || s.jsonl || s.tsv
		if (newick || bundle) && machine || newick && bundle {
			return errors.New("choose only one of --newick, --bundle, --json, --jsonl or --tsv")
		}
		if portable && !newick {
			return errors.New("--portable requires --newick")
		}
		if f.Changed("fields") && !machine {
			return errors.New("--fields requires --json, --jsonl or --tsv")
		}
		if err := taxonomy.ValidateTreeBounds(depth, limit); err != nil {
			if connect {
				return errors.New("limit must be 1–1000")
			}
			return err
		}
		available := columns
		if connect {
			available = output.SimplifiedFields
			if simplify && !f.Changed("fields") {
				fields = available.Names()
			}
		}
		available = output.ExportFields(available)
		if bundle {
			fields = available.Names()
		}
		p, err := available.Select(fields)
		if err != nil {
			return &failure{"INVALID_FIELD", 2, err}
		}
		ids, err := parseTaxIDs(args, connect)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		db, err := storage.Open(ctx, s.dir, s.pin)
		if err != nil {
			return operational(err)
		}
		defer db.Close()
		s.snapshot = db.Snapshot
		var tree taxonomy.Tree
		if connect {
			if stdin {
				ids, err = readSelection(cmd)
				if err != nil {
					return err
				}
			}
			selection, err := taxonomy.Select(ctx, db, ids)
			if err != nil {
				return operational(err)
			}
			tree, err = selection.ConnectingTree(ctx, db, limit)
			if err != nil {
				return operational(err)
			}
			if simplify {
				tree = tree.Simplify()
			}
			s.noteRedirects(cmd, selection)
		} else {
			root, err := s.canonical(cmd, db, ids[0])
			if err != nil {
				return err
			}
			tree, err = taxonomy.Subtree(ctx, db, root, depth, limit)
			if err != nil {
				return operational(err)
			}
		}
		switch {
		case portable:
			if tree.Truncated {
				fmt.Fprintln(cmd.ErrOrStderr(), "Tree truncated. Use --bundle to retain cutoff counts.")
			}
			return s.respond(cmd, nil, output.PortableNewick(tree))
		case newick:
			return s.respond(cmd, nil, output.Newick(tree, s.snapshot))
		case s.tsv:
			if tree.Truncated {
				fmt.Fprintln(cmd.ErrOrStderr(), "Tree truncated. Include omitted_children to locate cutoffs.")
			}
			return writeTSV(cmd, p, slices.Collect(tree.Preorder()))
		case s.json || s.jsonl || bundle:
			var data output.Object
			if connect {
				data = output.ConnectionRecord(tree, ids, limit, p)
			} else {
				data = output.TreeRecord(tree, depth, limit, p)
			}
			if bundle {
				obj := s.envelope()
				obj["data"] = data
				if err := output.TreeBundle(cmd.OutOrStdout(), tree, obj, p); err != nil {
					return operational(err)
				}
				return nil
			}
			return s.respond(cmd, data, "")
		default:
			return s.respond(cmd, nil, output.TerminalTree(tree))
		}
	}
	return cmd
}

// Unlike a batch, all lines contribute to one atomic result.
func readSelection(cmd *cobra.Command) ([]taxonomy.ID, error) {
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	var ids []taxonomy.ID
	for item := range operands(ctx, cmd.InOrStdin()) {
		if item.err != nil {
			return nil, operational(item.err)
		}
		if len(ids) == maxSelectionInputs {
			return nil, fmt.Errorf("expected at most %d TaxIDs", maxSelectionInputs)
		}
		if item.oversized {
			return nil, &failure{"INPUT_TOO_LONG", 2, &taxonomy.InputError{Position: len(ids) + 1, Err: errors.New("TaxID exceeds 64 KiB")}}
		}
		id, err := taxonomy.ParseID(item.value)
		if err != nil {
			return nil, operational(&taxonomy.InputError{Position: len(ids) + 1, Err: err})
		}
		ids = append(ids, id)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, taxonomy.ErrEmptySelection
	}
	return ids, nil
}

func parseTaxIDs(args []string, positional bool) ([]taxonomy.ID, error) {
	ids := make([]taxonomy.ID, len(args))
	for i, arg := range args {
		id, err := taxonomy.ParseID(arg)
		if err != nil {
			if positional {
				err = &taxonomy.InputError{Position: i + 1, Err: err}
			}
			return nil, operational(err)
		}
		ids[i] = id
	}
	return ids, nil
}
