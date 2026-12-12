package cli

import (
	"errors"
	"fmt"
	"net"

	"github.com/guillechuma/taxogo/internal/explorer"
	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

func (s *session) serveCommand() *cobra.Command {
	var port int
	c := &cobra.Command{
		Use: "serve [TAXID]", Short: "Explore a pinned local snapshot on read-only loopback HTTP",
		Args:    cobra.MaximumNArgs(1),
		Example: "  taxogo serve 9605\n  taxogo serve --port 0 --json",
		RunE: func(cmd *cobra.Command, args []string) error {
			if port < 0 || port > 65535 {
				return errors.New("port must be 0–65535")
			}
			id := taxonomy.ID(1)
			if len(args) != 0 {
				parsed, err := taxonomy.ParseID(args[0])
				if err != nil {
					return operational(err)
				}
				id = parsed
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
			ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				return operational(err)
			}
			defer ln.Close()
			srv := explorer.Server{Index: db, Start: id, Version: version(), Assets: explorer.Assets()}
			url := fmt.Sprintf("http://%s/?snapshot=%s&taxid=%d", ln.Addr(), s.snapshot, id)
			if err := s.respond(cmd, output.Object{"url": url, "taxid": id, "root": root.ID}, url+"\n"); err != nil {
				return err
			}
			if err := srv.Serve(ctx, ln); err != nil {
				return operational(err)
			}
			return nil
		}}
	c.Flags().IntVar(&port, "port", 0, "loopback port (0 selects an available port)")
	return c
}

func describeServe(d, options output.Object) {
	options["--port"].(output.Object)["maximum"] = 65535
	schema := getSchema()
	schema["properties"].(output.Object)["data"] = output.Object{
		"type": "object", "required": []string{"url", "taxid", "root"},
		"properties": output.Object{"url": output.Object{"type": "string", "format": "uri"}, "taxid": output.Object{"type": "integer"}, "root": output.Object{"type": "integer"}},
	}
	d["success_schema"] = schema
	d["error_codes"] = []string{"USAGE", "INVALID_TAXID", "DELETED_TAXID", "UNKNOWN_TAXID", "DB_MISSING", "SNAPSHOT_NOT_FOUND", "INDEX_INCOMPATIBLE", "INDEX_CORRUPT", "IO_ERROR"}
	d["lifecycle"] = "One readiness response, then serve until interrupted."
}
