package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/spf13/cobra"
)

func (s *session) addDatabaseCommands(root *cobra.Command, queries ...*cobra.Command) {
	db := &cobra.Command{Use: "db", Short: "Inspect installed taxonomy data"}
	info := &cobra.Command{Use: "info", Short: "Describe the selected snapshot", Args: cobra.NoArgs, RunE: s.info}
	initCmd := &cobra.Command{Use: "init", Short: "Install a local taxonomy archive", Args: cobra.NoArgs, RunE: s.install}
	initCmd.Flags().StringVar(&s.from, "from", "", "local taxdump.tar.gz archive")
	for _, cmd := range append(queries, info, initCmd) {
		cmd.Flags().StringVar(&s.dir, "db", os.Getenv("TAXOGO_DB"), "database directory")
		if cmd != initCmd {
			cmd.Flags().StringVar(&s.pin, "snapshot", "", "pin an installed sha256 digest")
			cmd.PreRunE = func(cmd *cobra.Command, _ []string) error {
				if cmd.Flags().Changed("snapshot") && !storage.ValidSnapshot(s.pin) {
					return errors.New("expected sha256: followed by 64 lowercase hex digits")
				}
				return nil
			}
		}
		cmd.Flags().VisitAll(singleUse)
	}
	db.AddCommand(info)
	root.AddCommand(db, initCmd)
}

func (s *session) install(cmd *cobra.Command, args []string) error {
	if cmd.Flags().Changed("from") {
		if s.from == "" {
			return errors.New("--from requires an archive path")
		}
		pin, err := importer.Install(cmd.Context(), s.dir, s.from)
		if err != nil {
			return operational(err)
		}
		s.pin = pin
	}
	return s.info(cmd, args)
}

func (s *session) info(cmd *cobra.Command, _ []string) error {
	index, err := storage.Open(cmd.Context(), s.dir, s.pin)
	if err != nil {
		if errors.Is(err, storage.ErrMissing) && cmd.Name() == "init" {
			return errors.New("initial setup requires --from PATH")
		}
		return operational(err)
	}
	defer index.Close()
	s.snapshot = index.Snapshot
	info, err := index.Info(cmd.Context())
	if err != nil {
		return operational(err)
	}
	text := fmt.Sprintf("snapshot\t%s\nsource\t%s\nimported_at\t%s\nindex_format\t%s\ncurrent_count\t%d\nmerged_count\t%d\ndeleted_count\t%d\n", index.Snapshot, info.Source, info.ImportedAt, info.Format, info.Current, info.Merged, info.Deleted)
	return s.respond(cmd, info, text)
}
