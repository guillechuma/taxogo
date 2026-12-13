package cli

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/guillechuma/taxogo/internal/explorer"
	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

func (s *session) serveCommand() *cobra.Command {
	var port int
	var selection, stdin, full bool
	c := &cobra.Command{
		Use: "serve [TAXID...]", Short: "Explore a branch or connect multiple taxa on read-only loopback HTTP",
		Args: func(c *cobra.Command, args []string) error {
			if stdin {
				return cobra.NoArgs(c, args)
			}
			if selection || full {
				return cobra.RangeArgs(1, maxSelectionInputs)(c, args)
			}
			return cobra.MaximumNArgs(maxSelectionInputs)(c, args)
		},
		Example: "  taxogo serve 9605\n  taxogo serve 9606 9598 10090 --json\n  taxogo serve --stdin --full --json < taxids.txt",
		RunE: func(cmd *cobra.Command, args []string) error {
			if port < 0 || port > 65535 {
				return errors.New("port must be 0–65535")
			}
			multi := selection || full || stdin || len(args) > 1
			ids, err := parseTaxIDs(args, multi)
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
			id := taxonomy.ID(1)
			data := output.Object{}
			fragment := ""
			if multi {
				if stdin {
					ids, err = readSelection(cmd)
					if err != nil {
						return err
					}
				}
				id, fragment, err = s.prepareSelection(cmd, db, ids, full, data)
				if err != nil {
					return err
				}
			} else {
				if len(ids) > 0 {
					id = ids[0]
				}
				root, err := s.canonical(cmd, db, id)
				if err != nil {
					return err
				}
				data["root"] = root.ID
			}
			data["taxid"] = id
			ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				return operational(err)
			}
			defer ln.Close()
			srv := explorer.Server{Index: db, Start: id, Version: version(), Assets: explorer.Assets()}
			url := fmt.Sprintf("http://%s/?snapshot=%s&taxid=%d", ln.Addr(), s.snapshot, id) + fragment
			data["url"] = url
			if err := s.respond(cmd, data, url+"\n"); err != nil {
				return err
			}
			if err := srv.Serve(ctx, ln); err != nil {
				return operational(err)
			}
			return nil
		}}
	c.Flags().BoolVar(&selection, "selection", false, "open Selection even for one TaxID (automatic with multiple IDs)")
	c.Flags().BoolVar(&full, "full", false, "open Selection with every intermediate ancestor visible")
	c.Flags().BoolVar(&stdin, "stdin", false, "open Selection from 1–1,000 TaxIDs, one per line, instead of arguments")
	c.Flags().IntVar(&port, "port", 0, "loopback port (0 selects an available port)")
	return c
}

// Validate the full connection before binding, even for a compact launch.
func (s *session) prepareSelection(cmd *cobra.Command, db *storage.Index, ids []taxonomy.ID, full bool, data output.Object) (taxonomy.ID, string, error) {
	sel, err := taxonomy.Select(cmd.Context(), db, ids)
	if err != nil {
		return 0, "", operational(err)
	}
	tree, err := sel.ConnectingTree(cmd.Context(), db, taxonomy.MaxTreeNodes)
	if errors.Is(err, taxonomy.ErrConnectionLimit) {
		return 0, "", &failure{"TREE_LIMIT", 2, fmt.Errorf("the full connection exceeds %d nodes. Select fewer taxa", taxonomy.MaxTreeNodes)}
	}
	if err != nil {
		return 0, "", operational(err)
	}
	s.noteRedirects(cmd, sel)
	id := tree.Root.ID
	data["root"] = id
	data["view"] = "selection"
	data["inputs"] = ids
	data["simplified"] = !full
	selected := make([]taxonomy.ID, len(sel.Taxa))
	for i, t := range sel.Taxa {
		selected[i] = t.ID
	}
	data["selected"] = selected
	values := make([]string, len(ids))
	for i, v := range ids {
		values[i] = strconv.FormatInt(int64(v), 10)
	}
	fragment := "#selection=" + strings.Join(values, ",")
	if full {
		fragment += "&full=1"
	}
	return id, fragment, nil
}

func describeServe(d, options output.Object) {
	options["--port"].(output.Object)["maximum"] = 65535
	for _, flag := range []string{"--selection", "--full"} {
		options[flag].(output.Object)["min_arguments_without_stdin"] = 1
	}
	schema := getSchema()
	d["min_arguments"] = 0
	d["max_arguments"] = maxSelectionInputs
	d["selection"] = "Two or more TaxIDs, --selection, --full or --stdin open Selection. Compact unless --full. Validate the full connection before readiness."
	props := schema["properties"].(output.Object)
	props["redirects"] = redirectsSchema()
	ids := output.Object{"type": "array", "minItems": 1, "maxItems": maxSelectionInputs, "items": output.Object{"type": "integer", "minimum": 1, "maximum": taxonomy.MaxID}}
	props["data"] = output.Object{
		"type": "object", "required": []string{"url", "taxid", "root"},
		"properties": output.Object{"url": output.Object{"type": "string", "format": "uri"}, "taxid": output.Object{"type": "integer"}, "root": output.Object{"type": "integer"},
			"view": output.Object{"const": "selection"}, "inputs": ids, "selected": ids, "simplified": output.Object{"type": "boolean"}},
		"dependentRequired": output.Object{"view": []string{"inputs", "selected", "simplified"}},
	}
	d["success_schema"] = schema
	d["error_codes"] = []string{"USAGE", "TREE_LIMIT", "INPUT_TOO_LONG", "INVALID_TAXID", "DELETED_TAXID", "UNKNOWN_TAXID", "DB_MISSING", "SNAPSHOT_NOT_FOUND", "INDEX_INCOMPATIBLE", "INDEX_CORRUPT", "IO_ERROR"}
	d["lifecycle"] = "One readiness response, then serve until interrupted."
}
