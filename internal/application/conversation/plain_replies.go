package conversation

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/trezutil/trezutil/internal/domain"
)

var (
	payRe        = regexp.MustCompile(`(?i)\b(?:pay(?:er|ez|e|ment)?|paie(?:ment)?)\b`)
	searchVerbRe = regexp.MustCompile(`(?i)\b(?:cherche\w*|recherche\w*|trouve\w*|search\w*|find|looking for)`)
	buyVerbRe    = regexp.MustCompile(`(?i)(?:\b(?:acheter|achat|commander|buy|order|purchase)\b|\bach[eè]te(?:r|z|rais)?)`)
	vagueThingRe = regexp.MustCompile(`(?i)\b(?:quelque chose|qqch|(?:un|des) trucs?|something|anything)\b`)
	namedThingRe = regexp.MustCompile(`(?i)(?:\bacheter|\bach[eè]te|\bcommander|\bbuy|\border|\bpurchase)\s+(?:un|une|des|du|de la|a|an|some)\s+(.+)`)
	articleRe    = regexp.MustCompile(`(?i)^(?:un|une|des|du|de la|a|an|some)\s+`)
	politeRe     = regexp.MustCompile(`(?i)[\s,]*(?:s['’]il (?:vous|te) pla[iî]t|svp|stp|please)\s*$`)
)

// isNewRequest reports whether a reply asks for something else rather than
// answering the question in front of it: a search, or a wish to buy something
// not yet chosen.
func isNewRequest(text string) bool {
	if searchVerbRe.MatchString(text) {
		return true
	}
	wish, _ := purchaseWish(text)
	return wish
}

// purchaseWish reads a wish to buy that points at no offer shown: "je voudrais
// acheter quelque chose" (thing is empty) or "acheter un téléphone" (thing is
// "téléphone"). "achète-le" is not one.
func purchaseWish(text string) (wish bool, thing string) {
	if !buyVerbRe.MatchString(text) {
		return false, ""
	}
	if vagueThingRe.MatchString(text) {
		return true, ""
	}
	m := namedThingRe.FindStringSubmatch(text)
	if m == nil {
		return false, ""
	}
	thing = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(m[1]), ".!?"))
	thing = strings.TrimSpace(politeRe.ReplaceAllString(thing, ""))
	// "j'en achète un de plus", "commander une unité": a quantity of the offer
	// being looked at.
	fields := strings.Fields(strings.ToLower(thing))
	if len(fields) == 0 {
		return false, ""
	}
	switch fields[0] {
	case "de", "seul", "seule", "autre", "deuxième", "unité", "unités", "exemplaire", "exemplaires", "pièce", "pièces", "fois", "more", "unit", "units":
		return false, ""
	}
	return true, thing
}

var countWords = map[string]int{
	"un": 1, "une": 1, "deux": 2, "trois": 3, "quatre": 4, "cinq": 5, "six": 6, "sept": 7, "huit": 8, "neuf": 9, "dix": 10,
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"seul": 1, "seule": 1, "alone": 1, "couple": 2,
}

// countFillers are the words that may surround a number in an answer to "how
// many?".
var countFillers = map[string]bool{}

func init() {
	for _, w := range strings.Fields("je j'en en veux voudrais prends prendrai prendre seulement juste de la le les il me m'en faut s'il vous te plaît plait svp stp " +
		"nous on serons sommes sera moi pour environ au total x nuit nuits personne personnes adulte adultes unité unités unite unites pièce pièces exemplaire exemplaires " +
		"i i'll we want would like take need only just of for the a please will be are night nights person people unit units pieces adults me us") {
		countFillers[w] = true
	}
}

// countAnswer reads the number given in answer to "how many?" or "how many
// nights?": "2", "deux", "pour 4 personnes", "une semaine". A sentence that
// says anything else is not a number.
func countAnswer(name, text string) (int, bool) {
	words := strings.Fields(strings.ReplaceAll(strings.ToLower(text), "’", "'"))
	count, found, week := 0, 0, false
	for _, w := range words {
		w = strings.Trim(w, ".,;:!?()")
		if n, err := strconv.Atoi(w); err == nil {
			count, found = n, found+1
		} else if name == "nights" && (w == "semaine" || w == "semaines" || w == "week" || w == "weeks") {
			week = true
		} else if n, ok := countWords[w]; ok {
			// "a" and "une" before "semaine" are counted with it.
			count, found = n, found+1
		} else if w != "" && !countFillers[w] {
			return 0, false
		}
	}
	if week {
		if found == 0 {
			count, found = 1, 1
		}
		count *= 7
	}
	return count, found == 1 && count > 0
}

// isBareYesOrNo is a short agreement or refusal that asks for nothing by itself.
func isBareYesOrNo(text string) bool {
	return len(strings.Fields(text)) <= 3 && (isAffirmative(text) || isNegative(text))
}

// nothingToConfirm answers a yes or no that follows a finished order or booking,
// when no question is waiting: it must not start the same action again.
func nothingToConfirm(cx *domain.ConversationContext, text string) *domain.ConversationResponse {
	if cx.CurrentIntent == nil {
		return nil
	}
	// "oui je veux payer" after an order asks to pay it, not to order again.
	toPay := cx.CurrentIntent.ActionType == domain.ActionCreateOrder && len(strings.Fields(text)) <= 6 &&
		payRe.MatchString(text) && !buyVerbRe.MatchString(text)
	if !isBareYesOrNo(text) && !toPay {
		return nil
	}
	var next string
	switch cx.CurrentIntent.ActionType {
	case domain.ActionCreateOrder:
		next = tr(cx.Language, "An order is paid from your purchases on the Trezutil website. What else are you looking for?",
			"Une commande se paie depuis vos achats sur le site Trezutil. Que cherchez-vous d’autre ?")
	case domain.ActionCreateReservation, domain.ActionCancelReservation, domain.ActionCancelOrder:
		next = tr(cx.Language, "What else are you looking for?", "Que cherchez-vous d’autre ?")
	default:
		return nil
	}
	return domain.NewConversationResponse(tr(cx.Language, "There's nothing waiting for your confirmation. ", "Il n’y a rien à confirmer pour le moment. ")+next, cx.Language)
}
