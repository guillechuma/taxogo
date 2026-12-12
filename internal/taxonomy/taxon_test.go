package taxonomy

import "testing"

func TestParseID(t *testing.T) {
	for _, s := range []string{"", "0", "01", "-1", "+1", "1.0", " 1", "1 ", "9007199254740992", "human"} {
		if _, err := ParseID(s); err != ErrInvalid {
			t.Errorf("%q: %v", s, err)
		}
	}
	if n, err := ParseID("9007199254740991"); err != nil || n != 9007199254740991 {
		t.Fatal(n, err)
	}
}
