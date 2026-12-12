package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/spf13/cobra"
)

type pageOptions struct {
	limit, offset int
	count         bool
}

func (o *pageOptions) bind(cmd *cobra.Command) {
	f := cmd.Flags()
	f.IntVar(&o.limit, "limit", 50, "page size (1–1000)")
	f.IntVar(&o.offset, "offset", 0, "number of records to skip")
	f.BoolVar(&o.count, "count", false, "count all matching records instead of returning a page")
}

func (o pageOptions) validate(cmd *cobra.Command) error {
	f := cmd.Flags()
	if o.limit < 1 || o.limit > 1000 || o.offset < 0 {
		return errors.New("limit must be 1–1000 and offset must be nonnegative")
	}
	if o.count && (f.Changed("fields") || f.Changed("limit") || f.Changed("offset")) {
		return errors.New("--count excludes --fields, --limit and --offset")
	}

	return nil
}

func page[T any](s *session, cmd *cobra.Command, p output.Columns[T], items []T, more bool, limit, offset int) error {
	var next *int
	if more {
		n := offset + len(items)
		next = &n
	}
	if s.json || s.jsonl {
		rows := make([]output.Object, 0, len(items))
		for _, m := range items {
			rows = append(rows, p.Record(m))
		}
		obj := s.envelope()
		obj["data"] = rows
		obj["page"] = output.Object{"limit": limit, "offset": offset, "returned": len(rows), "next_offset": next}
		if err := output.JSON(cmd.OutOrStdout(), obj); err != nil {
			return operational(err)
		}
		return nil
	}
	if s.tsv {
		if next != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "More results available with --offset %d\n", *next)
		}
		return writeTSV(cmd, p, items)
	}
	var b strings.Builder
	for i, m := range items {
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

func (s *session) count(cmd *cobra.Command, n int64) error {
	text := fmt.Sprintln(n)
	if s.tsv {
		text = "count\n" + text
	}
	return s.respond(cmd, output.Object{"count": n}, text)
}

func single[T any](s *session, cmd *cobra.Command, p output.Columns[T], m T) error {
	if s.json || s.jsonl {
		return s.respond(cmd, p.Record(m), "")
	}
	if s.tsv {
		return writeTSV(cmd, p, []T{m})
	}
	if err := p.Text(cmd.OutOrStdout(), m); err != nil {
		return operational(err)
	}
	return nil
}

func writeTSV[T any](cmd *cobra.Command, p output.Columns[T], rows []T) error {
	if err := p.TSV(cmd.OutOrStdout(), rows); err != nil {
		return operational(err)
	}
	return nil
}
