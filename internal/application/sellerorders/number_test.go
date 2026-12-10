package sellerorders

import "testing"

func TestNumberComparesWholeNumbers(t *testing.T) {
	for _, same := range []string{"+243 899 000 111", "00243899000111", "0899000111", "243-899-000-111"} {
		if Number(same) != "243899000111" {
			t.Errorf("%q gave %q", same, Number(same))
		}
	}
	for _, other := range []string{"899000111", "+1 899 000 111", "000111", ""} {
		if Number(other) == "243899000111" {
			t.Errorf("%q must not match", other)
		}
	}
}
