package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

var tsvEscape = strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\n", "\\n", "\r", "\\r")

// TSV always emits the projected header, even when there are no records.
func (p Projection) TSV(w io.Writer, rows []taxonomy.Match) error {
	var b strings.Builder
	for i, f := range p {
		if i > 0 {
			b.WriteByte('\t')
		}
		b.WriteString(f.name)
	}
	b.WriteByte('\n')
	for _, row := range rows {
		for i, f := range p {
			if i > 0 {
				b.WriteByte('\t')
			}
			switch v := f.value(row).(type) {
			case nil:
				b.WriteString("\\N")
			case string:
				b.WriteString(tsvEscape.Replace(v))
			default:
				fmt.Fprint(&b, v)
			}
		}
		b.WriteByte('\n')
	}
	_, err := io.WriteString(w, b.String())
	return err
}
