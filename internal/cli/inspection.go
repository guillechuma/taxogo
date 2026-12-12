package cli

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

type inspectionOptions struct {
	pageOptions
	class, rank string
	seed        uint64
}

func (s *session) inspectionCommands() []*cobra.Command {
	return []*cobra.Command{
		inspectionCommand(s, "names TAXID", "List original name records, scientific names first", output.NameFields, s.listNames),
		inspectionCommand(s, "validate TAXID", "Inspect the requested TaxID and its current status", output.ValidationFields, s.validateID),
		inspectionCommand(s, "stats TAXID", "Summarize the subtree including the starting taxon", output.StatsFields, s.stats),
		inspectionCommand(s, "ranks TAXID", "Count taxa by raw rank, including the starting taxon", output.RankFields, s.ranks),
		inspectionCommand(s, "random", "Sample one current taxon uniformly, optionally by rank", output.TaxonFields, s.random),
	}
}

func inspectionCommand[T any](s *session, use, short string, columns output.Columns[T], run func(*cobra.Command, *storage.Index, taxonomy.ID, inspectionOptions, output.Columns[T]) error) *cobra.Command {
	var o inspectionOptions
	var fields, rawSeed string
	cmd := &cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(1)}
	f := cmd.Flags()
	defaults := columns.Names()
	switch cmd.Name() {
	case "random":
		cmd.Args = cobra.NoArgs
		defaults = output.Defaults
		f.StringVar(&o.rank, "rank", "", "require this rank label")
		f.StringVar(&rawSeed, "seed", "", "unsigned decimal seed for repeatable sampling")
	case "names":
		f.StringVar(&o.class, "name-class", "", "require this exact name class")
		o.bind(cmd)
	case "ranks":
		o.bind(cmd)
	}
	f.StringVar(&fields, "fields", defaults, "comma-separated output fields")
	cmd.RunE = func(c *cobra.Command, args []string) error {
		if f.Lookup("count") != nil {
			if err := o.validate(c); err != nil {
				return err
			}
		}
		if (f.Changed("name-class") && o.class == "") || (f.Changed("rank") && o.rank == "") {
			return errors.New("rank and name class cannot be empty")
		}
		if f.Changed("seed") {
			seed, err := strconv.ParseUint(rawSeed, 10, 64)
			if err != nil {
				return errors.New("seed must be an unsigned 64-bit decimal integer")
			}
			o.seed = seed
		}
		p, err := columns.Select(fields)
		if err != nil {
			return &failure{"INVALID_FIELD", 2, err}
		}
		var id taxonomy.ID
		if len(args) > 0 {
			id, err = taxonomy.ParseID(args[0])
			if err != nil {
				return operational(err)
			}
		}
		db, err := storage.Open(c.Context(), s.dir, s.pin)
		if err != nil {
			return operational(err)
		}
		defer db.Close()
		s.snapshot = db.Snapshot
		return run(c, db, id, o, p)
	}
	return cmd
}

func (s *session) canonical(cmd *cobra.Command, db *storage.Index, id taxonomy.ID) (taxonomy.Taxon, error) {
	t, err := db.Lookup(cmd.Context(), id)
	if err != nil {
		return t, operational(err)
	}
	s.noteRedirect(cmd, id, t.ID)
	return t, nil
}

func (s *session) noteRedirect(cmd *cobra.Command, id, current taxonomy.ID) {
	if id != current {
		s.redirect = output.Object{"from": id, "to": current}
		if !s.json && !s.jsonl {
			fmt.Fprintf(cmd.ErrOrStderr(), "TaxID %d merged into %d\n", id, current)
		}
	}
}

func (s *session) listNames(cmd *cobra.Command, db *storage.Index, id taxonomy.ID, o inspectionOptions, p output.Columns[taxonomy.Name]) error {
	t, err := s.canonical(cmd, db, id)
	if err != nil {
		return err
	}
	if o.count {
		n, err := db.NameCount(cmd.Context(), t.ID, o.class)
		if err != nil {
			return operational(err)
		}
		return s.count(cmd, n)
	}
	items, more, err := db.Names(cmd.Context(), t.ID, o.class, o.limit, o.offset)
	if err != nil {
		return operational(err)
	}
	return page(s, cmd, p, items, more, o.limit, o.offset)
}

func (s *session) validateID(cmd *cobra.Command, db *storage.Index, id taxonomy.ID, _ inspectionOptions, p output.Columns[taxonomy.Validation]) error {
	v, err := taxonomy.Validate(cmd.Context(), db, id)
	if err != nil {
		return operational(err)
	}
	if v.Current != nil {
		s.noteRedirect(cmd, id, *v.Current)
	}
	return single(s, cmd, p, v)
}

func (s *session) subtree(cmd *cobra.Command, db *storage.Index, id taxonomy.ID) (taxonomy.Stats, error) {
	t, err := s.canonical(cmd, db, id)
	if err != nil {
		return taxonomy.Stats{}, err
	}
	st, err := db.Stats(cmd.Context(), t)
	if err != nil {
		return st, operational(err)
	}
	return st, nil
}

func (s *session) stats(cmd *cobra.Command, db *storage.Index, id taxonomy.ID, _ inspectionOptions, p output.Columns[taxonomy.Stats]) error {
	st, err := s.subtree(cmd, db, id)
	if err != nil {
		return err
	}
	return single(s, cmd, p, st)
}

func (s *session) ranks(cmd *cobra.Command, db *storage.Index, id taxonomy.ID, o inspectionOptions, p output.Columns[taxonomy.RankCount]) error {
	st, err := s.subtree(cmd, db, id)
	if err != nil {
		return err
	}
	if o.count {
		return s.count(cmd, int64(len(st.Ranks)))
	}
	rows := st.Ranks[min(o.offset, len(st.Ranks)):]
	return page(s, cmd, p, rows[:min(o.limit, len(rows))], len(rows) > o.limit, o.limit, o.offset)
}

func (s *session) random(cmd *cobra.Command, db *storage.Index, _ taxonomy.ID, o inspectionOptions, p output.Projection) error {
	if !cmd.Flags().Changed("seed") {
		o.seed = rand.Uint64()
	}
	t, err := db.Random(cmd.Context(), o.rank, o.seed)
	if err != nil {
		return operational(err)
	}
	s.sample = output.Object{"algorithm": storage.SamplingAlgorithm, "seed": strconv.FormatUint(o.seed, 10)}
	if o.rank != "" {
		s.sample["rank"] = o.rank
	}
	if !s.json && !s.jsonl {
		fmt.Fprintf(cmd.ErrOrStderr(), "Sample %s --seed %d\n", storage.SamplingAlgorithm, o.seed)
	}
	return single(s, cmd, p, taxonomy.Match{Taxon: t})
}
