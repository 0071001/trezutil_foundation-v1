package domain

import (
	"errors"
	"testing"
)

// One number, one written form: everything a person may type for the same line gives the same E.164.
func TestParsePhone(t *testing.T) {
	for raw, want := range map[string]string{
		// A Congolese number, in every usual form.
		"+243812345678":      "+243812345678",
		"+243 81 234 5678":   "+243812345678",
		"243812345678":       "+243812345678",
		"00243 812 345 678":  "+243812345678",
		"0812345678":         "+243812345678",
		"081-234-56-78":      "+243812345678",
		"812345678":          "+243812345678",
		"+243 0812345678":    "+243812345678",
		"+243 (0) 812345678": "+243812345678",
		"+243 97 000 0000":   "+243970000000",
		"+243800000099":      "+243800000099", // the demonstration number of staging
		"+243810000201":      "+243810000201", // the integration tests' numbers
		// Other countries, with their prefix.
		"+33 6 12 34 56 78": "+33612345678",
		"0033612345678":     "+33612345678",
		"+1 202 555 0123":   "+12025550123",
		"+254 712 345678":   "+254712345678",
		"+32 470 12 34 56":  "+32470123456",
		"+86 138 0013 8000": "+8613800138000",
	} {
		got, err := ParsePhone(raw)
		if err != nil || got != want {
			t.Errorf("ParsePhone(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"", "   ", "abc", "08a2345678", "081234", "08123456789012", "+243 12", "+24381234567", "+2438123456789",
		"+243 212345678", "12345", "+0812345678", "812345678; DROP", "++243812345678", "+33 6 12", "+9999999999999999999999",
	} {
		if got, err := ParsePhone(raw); !errors.Is(err, ErrInvalidPhone) {
			t.Errorf("ParsePhone(%q) = %q, %v; want ErrInvalidPhone", raw, got, err)
		}
	}
}

// What WhatsApp reports as a sender is kept exactly as it is, and agrees with what the person types to sign in.
func TestNormalizePhone_ProviderNumbersAreUnchangedAndMatchTypedOnes(t *testing.T) {
	for _, waID := range []string{"+243812345678", "+33612345678", "+5215512345678", "+5491112345678", "+551187654321"} {
		got, err := NormalizePhone(waID)
		if err != nil || got != waID {
			t.Errorf("NormalizePhone(%q) = %q, %v: a provider's number must not change", waID, got, err)
		}
	}
	typed, err := ParsePhone("081 234 5678")
	if err != nil {
		t.Fatal(err)
	}
	if from, _ := NormalizePhone("+243812345678"); from != typed {
		t.Fatalf("one account for both: %q != %q", from, typed)
	}
	if got, _ := NormalizePhone("00243812345678"); got != "+243812345678" {
		t.Fatalf("00 prefix: %q", got)
	}
}
