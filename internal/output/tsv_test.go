package output

import (
	"strings"
	"testing"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

func TestTSV(t *testing.T) {
	p, err := TaxonFields.Select("name,parent,depth,is_leaf")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	m := taxonomy.Match{Taxon: taxonomy.Taxon{Name: "\\N\tone\r\ntwo", ChildCount: 1}}
	if err := p.TSV(&b, []taxonomy.Match{m}); err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != "name\tparent\tdepth\tis_leaf\n\\\\N\\tone\\r\\ntwo\t\\N\t0\tfalse\n" {
		t.Fatalf("%q", got)
	}
}
