package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
)

const maxOperand = 64 << 10

var errPartial = errors.New("batch completed with item errors")

type operand struct {
	value     string
	oversized bool
	err       error
}

// ReadSlice bounds memory even when a line is much larger than the limit.
// Reserve two extra bytes so an exact-limit operand can end in CRLF.
func readOperand(ctx context.Context, r *bufio.Reader) operand {
	line, err := r.ReadSlice('\n')
	oversized := err == bufio.ErrBufferFull
	for err == bufio.ErrBufferFull {
		if ctx.Err() != nil {
			return operand{err: ctx.Err()}
		}
		line, err = r.ReadSlice('\n')
	}
	if err != nil && (err != io.EOF || (!oversized && len(line) == 0)) {
		return operand{err: err}
	}
	if err == nil {
		line = bytes.TrimSuffix(line[:len(line)-1], []byte{'\r'})
	}
	if oversized || len(line) > maxOperand {
		return operand{oversized: true}
	}
	return operand{value: string(line)}
}

// Keep a blocked stdin read off the query loop so SIGINT can stop an idle pipe.
func operands(ctx context.Context, in io.Reader) <-chan operand {
	ch := make(chan operand)
	go func() {
		defer close(ch)
		r := bufio.NewReaderSize(in, maxOperand+2)
		for ctx.Err() == nil {
			item := readOperand(ctx, r)
			if item.err == io.EOF {
				return
			}
			select {
			case ch <- item:
			case <-ctx.Done():
				return
			}
			if item.err != nil {
				return
			}
		}
	}()
	return ch
}

func (s *session) batch(cmd *cobra.Command, p output.Projection, q taxonomy.NameQuery) error {
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	db, err := storage.Open(ctx, s.dir, s.pin)
	if err != nil {
		return operational(err)
	}
	defer db.Close()
	s.snapshot = db.Snapshot
	stream := operands(ctx, cmd.InOrStdin())
	var status error
	for line := 1; ; line++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case item, ok := <-stream:
			if !ok {
				return status
			}
			if item.err != nil {
				return operational(item.err)
			}
			obj := output.Envelope(s.snapshot)
			obj["line"] = line
			m, err := batchLookup(ctx, db, cmd.Name(), item, q, obj)
			if err != nil {
				var f *failure
				if !errors.As(err, &f) || (f.status != 2 && f.status != 3) {
					return err
				}
				obj["error"] = f.problem()
				status = errPartial
			} else {
				obj["data"] = p.Record(m)
			}
			if err := output.JSON(cmd.OutOrStdout(), obj); err != nil {
				return operational(err)
			}
		}
	}
}

func batchLookup(ctx context.Context, db *storage.Index, command string, item operand, q taxonomy.NameQuery, obj output.Object) (taxonomy.Match, error) {
	if item.oversized {
		return taxonomy.Match{}, &failure{"INPUT_TOO_LONG", 2, errors.New("operand exceeds 65536 bytes")}
	}
	if command == "resolve" {
		if err := setName(&q, item.value); err != nil {
			return taxonomy.Match{}, err
		}
		m, err := taxonomy.Resolve(ctx, db, q)
		if err != nil {
			return taxonomy.Match{}, operational(err)
		}
		return m, nil
	}
	id, err := taxonomy.ParseID(item.value)
	if err != nil {
		return taxonomy.Match{}, operational(err)
	}
	t, err := db.Lookup(ctx, id)
	if err != nil {
		return taxonomy.Match{}, operational(err)
	}
	if id != t.ID {
		obj["redirect"] = output.Object{"from": id, "to": t.ID}
	}
	return taxonomy.Match{Taxon: t}, nil
}
