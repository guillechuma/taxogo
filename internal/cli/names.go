package cli

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

type nameOptions struct {
	query         taxonomy.NameQuery
	fields        string
	limit, offset int
	count         bool
}

func (s *session) nameCommand(resolve bool) *cobra.Command {
	var opts nameOptions
	c := &cobra.Command{Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		return s.names(cmd, args[0], opts, resolve)
	}}
	f := c.Flags()
	f.StringVar(&opts.fields, "fields", output.MatchDefaults, "comma-separated match fields")
	f.StringVar(&opts.query.Rank, "rank", "", "require this rank label")
	f.StringVar(&opts.query.Class, "name-class", "", "require this name class")
	if resolve {
		c.Use = "resolve NAME"
		c.Short = "Resolve an exact name to one unambiguous TaxID"
	} else {
		c.Use = "search NAME"
		c.Short = "Find distinct taxa by exact name or prefix"
		f.BoolVar(&opts.query.Exact, "exact", false, "exclude prefix matches")
		f.IntVar(&opts.limit, "limit", 50, "page size (1–1000)")
		f.IntVar(&opts.offset, "offset", 0, "number of distinct taxa to skip")
		f.BoolVar(&opts.count, "count", false, "count all matching taxa instead of returning a page")
	}
	return c
}

func (s *session) names(cmd *cobra.Command, name string, o nameOptions, resolve bool) error {
	o.query.Key = taxonomy.NormalizeName(name)
	if o.query.Key == "" || !utf8.ValidString(name) {
		return &failure{"INVALID_NAME", 2, errors.New("expected a nonempty UTF-8 name")}
	}
	f := cmd.Flags()
	if (f.Changed("rank") && o.query.Rank == "") || (f.Changed("name-class") && o.query.Class == "") {
		return errors.New("rank and name class cannot be empty")
	}
	if !resolve && (o.limit < 1 || o.limit > 1000 || o.offset < 0) {
		return errors.New("limit must be 1–1000 and offset must be nonnegative")
	}
	if o.count && (f.Changed("fields") || f.Changed("limit") || f.Changed("offset")) {
		return errors.New("--count excludes --fields, --limit and --offset")
	}
	p, err := output.MatchFields.Select(o.fields)
	if err != nil {
		return &failure{"INVALID_FIELD", 2, err}
	}
	ctx := cmd.Context()
	db, err := storage.Open(ctx, s.dir, s.pin)
	if err != nil {
		return operational(err)
	}
	defer db.Close()
	s.snapshot = db.Snapshot
	if resolve {
		m, err := taxonomy.Resolve(ctx, db, o.query)
		if err != nil {
			return operational(err)
		}
		if s.json {
			return s.respond(cmd, p.Record(m), "")
		}
		if err = p.Text(cmd.OutOrStdout(), m); err != nil {
			return operational(err)
		}
		return nil
	}
	if o.count {
		n, err := db.CountNames(ctx, o.query)
		if err != nil {
			return operational(err)
		}
		return s.respond(cmd, output.Object{"count": n}, fmt.Sprintln(n))
	}
	matches, err := db.Search(ctx, o.query, o.limit, o.offset)
	if err != nil {
		return operational(err)
	}
	return s.page(cmd, p, matches, o.limit, o.offset)
}

func (s *session) page(cmd *cobra.Command, p output.Projection, result taxonomy.Matches, limit, offset int) error {
	var next *int
	if result.More {
		n := offset + len(result.Items)
		next = &n
	}
	if s.json {
		rows := make([]output.Object, 0, len(result.Items))
		for _, m := range result.Items {
			rows = append(rows, p.Record(m))
		}
		obj := output.Envelope(s.snapshot)
		obj["data"] = rows
		obj["page"] = output.Object{"limit": limit, "offset": offset, "returned": len(rows), "next_offset": next}
		if err := output.JSON(cmd.OutOrStdout(), obj); err != nil {
			return operational(err)
		}
		return nil
	}
	var b strings.Builder
	for i, m := range result.Items {
		if i > 0 {
			b.WriteByte('\n')
		}
		if err := p.Text(&b, m); err != nil {
			return operational(err)
		}
	}
	if next != nil {
		fmt.Fprintf(&b, "\nMore results available with --offset %d\n", *next)
	}
	_, err := fmt.Fprint(cmd.OutOrStdout(), b.String())
	if err != nil {
		return operational(err)
	}
	return nil
}
