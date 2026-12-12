package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type session struct {
	json                             bool
	dir, pin, fields, snapshot, from string
}

type failure struct {
	code   string
	status int
	err    error
}

func (f *failure) Error() string { return f.err.Error() }

var failures = map[error]failure{
	taxonomy.ErrInvalid:     {"INVALID_TAXID", 2, taxonomy.ErrInvalid},
	taxonomy.ErrDeleted:     {"DELETED_TAXID", 3, taxonomy.ErrDeleted},
	taxonomy.ErrUnknown:     {"UNKNOWN_TAXID", 3, taxonomy.ErrUnknown},
	storage.ErrMissing:      {"DB_MISSING", 4, storage.ErrMissing},
	storage.ErrSnapshot:     {"SNAPSHOT_NOT_FOUND", 4, storage.ErrSnapshot},
	storage.ErrIncompatible: {"INDEX_INCOMPATIBLE", 4, storage.ErrIncompatible},
	storage.ErrCorrupt:      {"INDEX_CORRUPT", 4, storage.ErrCorrupt},
}

func operational(err error) error {
	var ambiguous *taxonomy.Ambiguous
	if errors.As(err, &ambiguous) {
		return &failure{"AMBIGUOUS_NAME", 3, err}
	}
	if errors.Is(err, taxonomy.ErrNameNotFound) {
		return &failure{"NAME_NOT_FOUND", 3, err}
	}
	if errors.Is(err, importer.ErrInvalid) {
		return &failure{"INVALID_DUMP", 4, err}
	}
	if errors.Is(err, importer.ErrBusy) {
		return &failure{"DB_BUSY", 5, err}
	}
	if errors.Is(err, importer.ErrConflict) {
		return &failure{"SNAPSHOT_CONFLICT", 4, err}
	}
	if f, ok := failures[err]; ok {
		return &f
	}
	return &failure{"IO_ERROR", 5, err}
}

func Run(ctx context.Context, args []string, out, stderr io.Writer) int {
	s := &session{}
	root := s.command()
	root.SetArgs(args)
	root.SetOut(out)
	root.SetErr(stderr)
	err := root.ExecuteContext(ctx)
	if ctx.Err() != nil {
		return 130
	}
	if err == nil {
		return 0
	}
	var f *failure
	if !errors.As(err, &f) {
		f = &failure{"USAGE", 2, err}
	}
	// Parsing can fail before Cobra reaches the output flag.
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--json" || arg == "--json=true" {
			s.json = true
		}
	}
	if s.json {
		obj := output.Envelope(s.snapshot)
		problem := output.Object{"code": f.code, "message": f.Error(), "retryable": f.code == "DB_BUSY"}
		var ambiguous *taxonomy.Ambiguous
		if errors.As(f.err, &ambiguous) {
			candidates := make([]output.Object, 0, len(ambiguous.Items))
			for _, m := range ambiguous.Items {
				candidates = append(candidates, output.Object{"taxid": m.ID, "name": m.Name})
			}
			problem["details"] = output.Object{"candidates": candidates, "has_more": ambiguous.More}
		}
		obj["error"] = problem
		output.JSON(stderr, obj)
	} else {
		fmt.Fprintf(stderr, "%s: %s\n", f.code, f)
	}
	return f.status
}

func (s *session) command() *cobra.Command {
	root := &cobra.Command{Use: "taxogo", Short: "Query a local NCBI taxonomy snapshot", SilenceErrors: true, SilenceUsage: true}
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().BoolVar(&s.json, "json", false, "write a versioned JSON response")
	get := &cobra.Command{Use: "get TAXID", Short: "Look up a current or merged TaxID", Args: cobra.ExactArgs(1), RunE: s.get}
	get.Flags().StringVar(&s.fields, "fields", output.Defaults, "comma-separated taxon fields")
	root.AddCommand(get,
		&cobra.Command{Use: "commands", Short: "List available commands", Args: cobra.NoArgs, RunE: s.commands},
		&cobra.Command{Use: "schema COMMAND [SUBCOMMAND]", Short: "Describe an available command", Args: cobra.RangeArgs(1, 2), RunE: s.schema},
		&cobra.Command{Use: "version", Short: "Show binary and contract versions", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			return s.respond(cmd, output.Object{"version": "dev", "schema_versions": []int{1}}, "taxogo dev (schema 1)\n")
		}})
	root.PersistentFlags().VisitAll(singleUse)
	search, resolve := s.nameCommand(false), s.nameCommand(true)
	root.AddCommand(search, resolve)
	s.addDatabaseCommands(root, get, search, resolve)
	return root
}

func (s *session) respond(cmd *cobra.Command, data any, text string) error {
	var err error
	if s.json {
		obj := output.Envelope(s.snapshot)
		obj["data"] = data
		err = output.JSON(cmd.OutOrStdout(), obj)
	} else {
		_, err = io.WriteString(cmd.OutOrStdout(), text)
	}
	if err != nil {
		return operational(err)
	}
	return nil
}

func (s *session) get(cmd *cobra.Command, args []string) error {
	p, err := output.TaxonFields.Select(s.fields)
	if err != nil {
		return &failure{"INVALID_FIELD", 2, err}
	}
	id, err := taxonomy.ParseID(args[0])
	if err != nil {
		return operational(err)
	}
	db, err := storage.Open(cmd.Context(), s.dir, s.pin)
	if err != nil {
		return operational(err)
	}
	defer db.Close()
	s.snapshot = db.Snapshot
	return s.lookup(cmd, db, id, p)
}

func (s *session) lookup(cmd *cobra.Command, reader taxonomy.Reader, id taxonomy.ID, p output.Projection) error {
	t, err := reader.Lookup(cmd.Context(), id)
	if err != nil {
		return operational(err)
	}
	if s.json {
		obj := output.Envelope(s.snapshot)
		obj["data"] = p.Record(taxonomy.Match{Taxon: t})
		if id != t.ID {
			obj["redirect"] = output.Object{"from": id, "to": t.ID}
		}
		err = output.JSON(cmd.OutOrStdout(), obj)
	} else {
		if id != t.ID {
			fmt.Fprintf(cmd.ErrOrStderr(), "TaxID %d merged into %d\n", id, t.ID)
		}
		err = p.Text(cmd.OutOrStdout(), taxonomy.Match{Taxon: t})
	}
	if err != nil {
		return operational(err)
	}
	return nil
}

type scalar struct {
	pflag.Value
	seen bool
}

func singleUse(f *pflag.Flag) { f.Value = &scalar{Value: f.Value} }
func (s *scalar) Set(value string) error {
	if s.seen {
		return errors.New("option may only be specified once")
	}
	s.seen = true
	return s.Value.Set(value)
}
