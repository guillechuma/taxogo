package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/debug"

	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Set by release builds. Versioned go installs already carry a module version.
var releaseVersion string

func version() string {
	if releaseVersion != "" {
		return releaseVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

type session struct {
	sample                   output.Object
	json, jsonl, tsv, stdin  bool
	dir, pin, snapshot, from string
	redirect                 output.Object
	redirects                []output.Object
}

type failure struct {
	code   string
	status int
	err    error
}

func (f *failure) Error() string { return f.err.Error() }

var failures = map[error]failure{
	taxonomy.ErrConnectionLimit: {"TREE_LIMIT", 2, taxonomy.ErrConnectionLimit},
	taxonomy.ErrNoMatch:         {"NO_MATCH", 3, taxonomy.ErrNoMatch},
	taxonomy.ErrHierarchy:       {"INDEX_CORRUPT", 4, taxonomy.ErrHierarchy},
	taxonomy.ErrInvalid:         {"INVALID_TAXID", 2, taxonomy.ErrInvalid},
	taxonomy.ErrDeleted:         {"DELETED_TAXID", 3, taxonomy.ErrDeleted},
	taxonomy.ErrUnknown:         {"UNKNOWN_TAXID", 3, taxonomy.ErrUnknown},
	storage.ErrMissing:          {"DB_MISSING", 4, storage.ErrMissing},
	storage.ErrSnapshot:         {"SNAPSHOT_NOT_FOUND", 4, storage.ErrSnapshot},
	storage.ErrIncompatible:     {"INDEX_INCOMPATIBLE", 4, storage.ErrIncompatible},
	storage.ErrCorrupt:          {"INDEX_CORRUPT", 4, storage.ErrCorrupt},
}

func operational(err error) *failure {
	if input, ok := err.(*taxonomy.InputError); ok {
		f := operational(input.Err)
		f.err = input
		return f
	}
	var ambiguous *taxonomy.Ambiguous
	if errors.As(err, &ambiguous) {
		return &failure{"AMBIGUOUS_NAME", 3, err}
	}
	if errors.Is(err, taxonomy.ErrNameNotFound) {
		return &failure{"NAME_NOT_FOUND", 3, err}
	}
	if errors.Is(err, importer.ErrDownload) {
		return &failure{"DOWNLOAD_FAILED", 5, err}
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

func Run(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	s := &session{}
	root := s.command()
	root.SetArgs(args)
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(stderr)
	err := root.ExecuteContext(ctx)
	if ctx.Err() != nil {
		return 130
	}
	if err == nil {
		return 0
	}
	if err == errPartial {
		return 6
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
		if arg == "--json" || arg == "--json=true" || arg == "--jsonl" || arg == "--jsonl=true" {
			s.json = true
		}
	}
	if s.json || s.jsonl {
		obj := output.Envelope(s.snapshot)
		obj["error"] = f.problem()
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
	root.AddCommand(
		&cobra.Command{Use: "commands", Short: "List available commands", Args: cobra.NoArgs, RunE: s.commands},
		&cobra.Command{Use: "schema COMMAND [SUBCOMMAND]", Short: "Describe an available command", Args: cobra.RangeArgs(1, 2), RunE: s.schema},
		&cobra.Command{Use: "version", Short: "Show binary and contract versions", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			v := version()
			return s.respond(cmd, output.Object{"version": v, "schema_versions": []int{1}}, "taxogo "+v+" (schema 1)\n")
		}})
	root.PersistentFlags().VisitAll(singleUse)
	search, resolve := s.nameCommand(false), s.nameCommand(true)
	queries := []*cobra.Command{search, resolve, s.treeCommand(false), s.treeCommand(true)}
	for _, spec := range navigation {
		queries = append(queries, s.taxonCommand(spec))
	}
	queries = append(queries, s.relationshipCommands()...)
	queries = append(queries, s.inspectionCommands()...)
	for _, cmd := range queries {
		if cmd.Name() == "get" || cmd.Name() == "resolve" {
			cmd.Example = "  taxogo " + cmd.Name() + " --stdin --jsonl < operands.txt"
			cmd.Flags().BoolVar(&s.stdin, "stdin", false, "read one operand per line (requires --jsonl, no positional input)")
			cmd.Args = func(c *cobra.Command, args []string) error {
				if s.stdin {
					if !s.jsonl || len(args) > 0 {
						return errors.New("--stdin requires --jsonl and no positional input")
					}
					return nil
				}
				return cobra.ExactArgs(1)(c, args)
			}
		}
		cmd.Flags().BoolVar(&s.jsonl, "jsonl", false, "write one JSON envelope per input")
		cmd.Flags().BoolVar(&s.tsv, "tsv", false, "write a tab-separated table with a header")
	}
	root.PersistentPreRunE = func(_ *cobra.Command, _ []string) error {
		if (s.json && s.jsonl) || (s.tsv && (s.json || s.jsonl)) {
			return errors.New("choose only one of --json, --jsonl or --tsv")
		}
		return nil
	}
	queries = append(queries, s.serveCommand())
	root.AddCommand(queries...)
	s.addDatabaseCommands(root, queries...)
	return root
}

func (s *session) respond(cmd *cobra.Command, data any, text string) error {
	var err error
	if s.json || s.jsonl {
		obj := s.envelope()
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

func (s *session) envelope() output.Object {
	obj := output.Envelope(s.snapshot)
	if s.sample != nil {
		obj["sample"] = s.sample
	}
	if len(s.redirects) > 0 {
		obj["redirects"] = s.redirects
	}
	if s.redirect != nil {
		obj["redirect"] = s.redirect
	}
	return obj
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

func (f *failure) problem() output.Object {
	problem := output.Object{"code": f.code, "message": f.Error(), "retryable": f.code == "DB_BUSY"}
	var input *taxonomy.InputError
	if errors.As(f.err, &input) {
		problem["details"] = output.Object{"position": input.Position}
	}
	var ambiguous *taxonomy.Ambiguous
	if errors.As(f.err, &ambiguous) {
		candidates := make([]output.Object, 0, len(ambiguous.Items))
		for _, m := range ambiguous.Items {
			candidates = append(candidates, output.Object{"taxid": m.ID, "name": m.Name})
		}
		problem["details"] = output.Object{"candidates": candidates, "has_more": ambiguous.More}
	}

	return problem
}
