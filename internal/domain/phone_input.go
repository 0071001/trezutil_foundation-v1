package domain

import (
	"strconv"
	"strings"

	"github.com/nyaruka/phonenumbers"
)

// DefaultPhoneRegion is the country a number written without a country code belongs to.
const DefaultPhoneRegion = "CD"

// ParsePhone reads a number a person typed (sign-in, adding a number to an account, an invitation) and returns it in
// E.164, with libphonenumber's rules. Accepted: "+243 81 234 5678", "00243812345678", "243812345678",
// "0812345678", "812345678", and any other country with its "+" (or "00") prefix. The trunk zero some people keep
// after the country code ("+243 081…") is removed, so one number has one written form and one account.
//
// A number WhatsApp itself reports (a verified sender) goes through NormalizePhone, which keeps it as it is written.
func ParsePhone(raw string) (string, error) {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && b.Len() == 0:
			b.WriteRune(r)
		case strings.ContainsRune(" -.()/  \t", r):
			// the separators people write numbers with
		default:
			return "", ErrInvalidPhone
		}
	}
	number := b.String()
	if strings.HasPrefix(number, "00") {
		number = "+" + number[2:]
	}
	// "243812345678": the country code written without its "+".
	if !strings.HasPrefix(number, "+") && strings.HasPrefix(number, "243") && len(number) >= 12 {
		number = "+" + number
	}
	if number == "" || len(number) > 20 {
		return "", ErrInvalidPhone
	}
	parsed, err := phonenumbers.Parse(number, DefaultPhoneRegion)
	if err != nil {
		return "", ErrInvalidPhone
	}
	if parsed.GetCountryCode() == 243 {
		// Congolese mobile numbers have nine digits starting with 8 or 9. New operator ranges appear before the
		// library knows them, so the shape is what is checked here, not the list of ranges.
		national := strconv.FormatUint(parsed.GetNationalNumber(), 10)
		if len(national) != 9 || (national[0] != '8' && national[0] != '9') {
			return "", ErrInvalidPhone
		}
	} else if !phonenumbers.IsPossibleNumber(parsed) {
		return "", ErrInvalidPhone
	}
	e164 := phonenumbers.Format(parsed, phonenumbers.E164)
	if !phoneRegex.MatchString(e164) {
		return "", ErrInvalidPhone
	}
	return e164, nil
}
