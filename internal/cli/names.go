package cli

import (
	"errors"
	"unicode/utf8"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

type nameOptions struct {
	query  taxonomy.NameQuery
	fields string
	pageOptions
}

func (s *session) nameCommand(resolve bool) *cobra.Command {
	var opts nameOptions
	c := &cobra.Command{Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		return s.names(cmd, args, opts, resolve)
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
		opts.bind(c)
	}
	return c
}

func (s *session) names(cmd *cobra.Command, args []string, o nameOptions, resolve bool) error {
	f := cmd.Flags()
	if (f.Changed("rank") && o.query.Rank == "") || (f.Changed("name-class") && o.query.Class == "") {
		return errors.New("rank and name class cannot be empty")
	}
	if !resolve {
		if err := o.validate(cmd); err != nil {
			return err
		}
	}
	p, err := output.MatchFields.Select(o.fields)
	if err != nil {
		return &failure{"INVALID_FIELD", 2, err}
	}
	if s.stdin {
		return s.batch(cmd, p, o.query)
	}
	if err := setName(&o.query, args[0]); err != nil {
		return err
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
		return single(s, cmd, p, m)
	}
	if o.count {
		n, err := db.CountNames(ctx, o.query)
		if err != nil {
			return operational(err)
		}
		return s.count(cmd, n)
	}
	matches, err := db.Search(ctx, o.query, o.limit, o.offset)
	if err != nil {
		return operational(err)
	}
	return page(s, cmd, p, matches.Items, matches.More, o.limit, o.offset)
}

func setName(q *taxonomy.NameQuery, name string) error {
	q.Key = taxonomy.NormalizeName(name)
	if q.Key == "" || !utf8.ValidString(name) {
		return &failure{"INVALID_NAME", 2, errors.New("expected a nonempty UTF-8 name")}
	}
	return nil
}
