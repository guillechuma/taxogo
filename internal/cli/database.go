package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/spf13/cobra"
)

func (s *session) addDatabaseCommands(root *cobra.Command, queries ...*cobra.Command) {
	db := &cobra.Command{Use: "db", Short: "Inspect installed taxonomy data"}
	info := &cobra.Command{Use: "info", Short: "Describe the selected snapshot", Args: cobra.NoArgs, RunE: s.info}
	initCmd := &cobra.Command{Use: "init", Short: "Initialize from NCBI or a local archive, reusing an active snapshot", Args: cobra.NoArgs, RunE: s.install}
	update := &cobra.Command{Use: "update", Short: "Install and activate a snapshot, keeping previous versions", Args: cobra.NoArgs, RunE: s.install}
	list := &cobra.Command{Use: "list", Short: "List installed snapshots and the active selection", Args: cobra.NoArgs, RunE: s.list}
	use := &cobra.Command{Use: "use SNAPSHOT", Short: "Check and activate an installed snapshot", Args: cobra.ExactArgs(1), RunE: s.use}
	verify := &cobra.Command{Use: "verify", Short: "Verify the selected index and taxonomy consistency", Args: cobra.NoArgs, RunE: s.verify}
	for _, cmd := range []*cobra.Command{initCmd, update} {
		cmd.Flags().StringVar(&s.from, "from", "", "use a local taxdump.tar.gz instead of downloading")
	}
	for _, cmd := range append(queries, info, verify) {
		cmd.Flags().StringVar(&s.pin, "snapshot", "", "pin an installed sha256 digest")
		cmd.PreRunE = func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("snapshot") && !storage.ValidSnapshot(s.pin) {
				return errInvalidPin
			}
			return nil
		}
	}
	for _, cmd := range append(queries, info, verify, list, use, initCmd, update) {
		cmd.Flags().StringVar(&s.dir, "db", os.Getenv("TAXOGO_DB"), "database directory")
		cmd.Flags().VisitAll(singleUse)
	}
	db.AddCommand(info, list, use, verify)
	root.AddCommand(db, initCmd, update)
}

var errInvalidPin = errors.New("expected sha256: followed by 64 lowercase hex digits")

func (s *session) install(cmd *cobra.Command, args []string) error {
	if cmd.Flags().Changed("from") && s.from == "" {
		return errors.New("--from requires an archive path")
	}
	install := importer.Install
	if cmd.Name() == "update" {
		install = importer.Update
	}
	pin, err := install(cmd.Context(), s.dir, s.from)
	if err != nil {
		return operational(err)
	}
	s.pin = pin
	return s.info(cmd, args)
}

func (s *session) use(cmd *cobra.Command, args []string) error {
	if !storage.ValidSnapshot(args[0]) {
		return errInvalidPin
	}
	pin, err := importer.Use(cmd.Context(), s.dir, args[0])
	if err != nil {
		return operational(err)
	}
	s.pin = pin
	return s.info(cmd, args)
}

func (s *session) list(cmd *cobra.Command, _ []string) error {
	items, err := storage.List(cmd.Context(), s.dir)
	if err != nil {
		return operational(err)
	}
	var text strings.Builder
	for _, item := range items {
		marker := " "
		if item.Active {
			marker = "*"
			s.snapshot = item.Snapshot
		}
		fmt.Fprintf(&text, "%s %s\t%s\t%d taxa\t%s\n", marker, item.Snapshot, item.ImportedAt, item.Current, item.Source)
	}
	if len(items) == 0 {
		text.WriteString("No snapshots installed. Run taxogo init.\n")
	}
	return s.respond(cmd, items, text.String())
}

func (s *session) verify(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	index, err := storage.Open(ctx, s.dir, s.pin)
	if err != nil {
		return operational(err)
	}
	defer index.Close()
	s.snapshot = index.Snapshot
	digest, err := index.Verify(ctx)
	if err != nil {
		return operational(err)
	}
	data := output.Object{"valid": true, "index_digest": nil}
	message := "legacy index without a stored checksum"
	if digest != "" {
		data["index_digest"] = digest
		message = "index " + digest
	}
	return s.respond(cmd, data, fmt.Sprintf("Verified %s (%s)\n", s.snapshot, message))
}

func (s *session) info(cmd *cobra.Command, _ []string) error {
	index, err := storage.Open(cmd.Context(), s.dir, s.pin)
	if err != nil {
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
