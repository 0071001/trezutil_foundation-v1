// Package publishing turns what a seller writes on WhatsApp (a photo and a few lines) into a structured offer, and
// publishes it once the seller has said yes. The reading is done with plain rules, so it works without a model, costs
// nothing and always gives the same answer; a model can refine it (Refiner) but is never required.
package publishing

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Fields is what could be read of an offer.
type Fields struct {
	Title       string
	Description string
	Price       float64 // in the currency's major unit; 0 when none was written
	Currency    string  // "USD" or "CDF"; "" when the price had no currency
	Service     bool    // a service rather than goods
	Negotiable  bool
	Quantity    int // stock, 0 when none was written
}

var (
	priceRe      = regexp.MustCompile(`(?i)(\d{1,3}(?:[ .\x{00a0}\x{202f}]\d{3})+|\d+)(?:[.,](\d{1,2}))?\s*(\$|us\s*\$|usd|dollars?|fc|cdf|francs?(?:\s+congolais)?)(?:\b|\s|$)`)
	priceWordRe  = regexp.MustCompile(`(?i)(?:^|\s)(?:(?:prix|price)\s*:?\s*|[àa]\s+)(\d{1,3}(?:[ .\x{00a0}\x{202f}]\d{3})+|\d+)(?:[.,](\d{1,2}))?(?:\s|$)`)
	quantityRe   = regexp.MustCompile(`(?i)(?:\bstock\s*:?\s*(\d{1,5})\b|\b(\d{1,5})\s*(?:pi[èe]ces?|pcs|unit[ée]s?|exemplaires?|disponibles?)\b)`)
	negotiableRe = regexp.MustCompile(`(?i)\b(?:n[ée]gociables?|[àa]\s+d[ée]battre|prix\s+[àa]\s+discuter|negotiable)\b`)
	serviceRe    = regexp.MustCompile(`(?i)\b(?:service|prestation|r[ée]paration|installation|d[ée]pannage|cours|formation|coaching|nettoyage|plomberie|[ée]lectricit[ée]|menuiserie|ma[çc]onnerie|coiffure|livraison\s+de\s+colis|transport|d[ée]m[ée]nagement|photographe|traiteur|location\s+de\s+salle)\b`)
	labelRe      = regexp.MustCompile(`(?i)(?:^|\s)(?:prix|price|tarif|[àa]|pour|at)\s*:?\s*$`)
	spaceRe      = regexp.MustCompile(`[ \t\x{00a0}]+`)
	leadRe       = regexp.MustCompile(`(?i)^\s*(?:je\s+(?:vends?|propose|offre)|à\s+vendre|a\s+vendre|vente\s+de|nouveau(?:té)?\s*:?|promo\s*:?)\s+`)
)

// number reads "1 250", "25.000", "40" and "40,50" as a number.
func number(whole, cents string) float64 {
	digits := strings.NewReplacer(" ", "", ".", "", " ", "", " ", "").Replace(whole)
	v, err := strconv.ParseFloat(digits, 64)
	if err != nil {
		return 0
	}
	if cents != "" {
		c, _ := strconv.ParseFloat("0."+cents, 64)
		v += c
	}
	return v
}

func currencyOf(word string) string {
	w := strings.ToLower(strings.ReplaceAll(word, " ", ""))
	switch {
	case strings.HasPrefix(w, "fc"), strings.HasPrefix(w, "cdf"), strings.HasPrefix(w, "franc"):
		return "CDF"
	}
	return "USD"
}

// Parse reads a seller's message: a price with its currency, a stock, "négociable", whether it is a service, and a
// title and description from the words that are left.
func Parse(text string) Fields {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r", ""))
	var f Fields
	rest := text

	if m := priceRe.FindStringSubmatchIndex(rest); m != nil {
		f.Price = number(rest[m[2]:m[3]], sub(rest, m, 4))
		f.Currency = currencyOf(rest[m[6]:m[7]])
		rest = rest[:m[0]] + " " + rest[m[1]:]
	} else if m := priceWordRe.FindStringSubmatchIndex(rest); m != nil {
		f.Price = number(rest[m[2]:m[3]], sub(rest, m, 4))
		rest = rest[:m[0]] + " " + rest[m[1]:]
	}
	if m := quantityRe.FindStringSubmatchIndex(rest); m != nil {
		for _, g := range []int{2, 4} {
			if m[g] >= 0 {
				f.Quantity, _ = strconv.Atoi(rest[m[g]:m[g+1]])
			}
		}
		rest = rest[:m[0]] + " " + rest[m[1]:]
	}
	if negotiableRe.MatchString(rest) {
		f.Negotiable = true
		rest = negotiableRe.ReplaceAllString(rest, " ")
	}
	f.Service = serviceRe.MatchString(text)

	// Title: the first line (or sentence) once the words about price and stock are out; the rest is the description.
	lines := []string{}
	for _, l := range strings.Split(rest, "\n") {
		if l = clean(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return f
	}
	for i := range lines {
		lines[i] = clean(labelRe.ReplaceAllString(lines[i], ""))
	}
	first := leadRe.ReplaceAllString(lines[0], "")
	title, tail := first, ""
	// The first clause is the title when it is long enough to name the thing; the rest of the line describes it.
	if i := strings.IndexAny(first, ".!?;,"); i >= 10 && i < len(first)-1 {
		title, tail = first[:i], strings.TrimSpace(first[i+1:])
	}
	title = strings.Trim(title, " ,:-–—.")
	if len(title) > 80 {
		title = cut(title, 80)
	}
	f.Title = upperFirst(title)
	var desc []string
	if tail != "" {
		desc = append(desc, tail)
	}
	desc = append(desc, lines[1:]...)
	f.Description = strings.TrimSpace(strings.Join(desc, "\n"))
	if len(f.Description) > 1500 {
		f.Description = cut(f.Description, 1500)
	}
	return f
}

func sub(s string, m []int, g int) string {
	if g+1 < len(m) && m[g] >= 0 {
		return s[m[g]:m[g+1]]
	}
	return ""
}

func clean(s string) string {
	return strings.Trim(spaceRe.ReplaceAllString(s, " "), " ,;:-–—")
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	if i := strings.LastIndex(s, " "); i > n/2 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func upperFirst(s string) string {
	for i, r := range s {
		return string(unicode.ToUpper(r)) + s[i+len(string(r)):]
	}
	return s
}

// Merge takes into a draft what a new message adds: a field written now replaces the old one, a missing one is kept.
func (f Fields) Merge(next Fields) Fields {
	if next.Title != "" {
		f.Title = next.Title
	}
	if next.Description != "" {
		f.Description = next.Description
	}
	if next.Price > 0 {
		f.Price = next.Price
		if next.Currency != "" {
			f.Currency = next.Currency
		}
	}
	if next.Quantity > 0 {
		f.Quantity = next.Quantity
	}
	f.Negotiable = f.Negotiable || next.Negotiable
	f.Service = f.Service || next.Service
	return f
}
