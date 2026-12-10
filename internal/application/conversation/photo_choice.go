package conversation

import (
	"context"
	"regexp"
	"strings"

	"github.com/trezutil/trezutil/internal/application/publishing"
	"github.com/trezutil/trezutil/internal/domain"
)

// A photo sent on its own does not say what the person wants: to sell what is on it, or to find it. Trezutil asks, in
// one line with two answers. A caption that already says it (a price: an offer; "you have this?": a search) is taken
// at its word and nothing is asked.

// PhotoDescriber names what is on a photo, in a few words usable as a search. Optional: without one (or when it fails)
// the person is asked to say it.
type PhotoDescriber interface {
	Describe(ctx context.Context, photoURL string) (string, error)
}

// WithPhotoDescriber enables searching from the picture itself.
func (p *ConversationProcessor) WithPhotoDescriber(d PhotoDescriber) *ConversationProcessor {
	p.describer = d
	return p
}

const (
	pubChoose   = "choose"   // a photo waits for "publish or search?"
	pubDescribe = "describe" // searching: waiting for the words of what is on the photo
)

var (
	choosePublishRe = regexp.MustCompile(`(?i)^\s*(?:1(?:\s*[.)-]\s*publi\w*)?|publi\w*(?:\s+(?:un\s+)?(?:article|produit|plat|annonce))?|(?:je\s+(?:veux|voudrais)\s+)?(?:publier|vendre)(?:\s+(?:un\s+article|ça|ca|cela))?|vendre|sell|publish)\s*[.!]*$`)
	chooseSearchRe  = regexp.MustCompile(`(?i)^\s*(?:2(?:\s*[.)-]\s*(?:recherch\w*|cherch\w*))?|(?:je\s+(?:veux|voudrais)\s+)?(?:rechercher|chercher|acheter|trouver)(?:\s+(?:un\s+article|ça|ca|cela|par\s+photo))?|recherche(?:\s+par\s+photo)?|search|buy)\s*[.!]*$`)
	captionSellsRe  = regexp.MustCompile(`(?i)(?:^|\s)(?:à\s+vendre|a\s+vendre|je\s+vends|je\s+veux\s+vendre|publier|mettre\s+en\s+vente|for\s+sale)(?:\s|$|[.!,])`)
	captionSeeksRe  = regexp.MustCompile(`(?i)(?:\bje\s+(?:cherche|recherche|veux\s+acheter|voudrais\s+acheter)\b|\b(?:avez[- ]vous|vous\s+avez|tu\s+as|as[- ]tu|où\s+trouver|ou\s+trouver|combien|looking\s+for|do\s+you\s+have)\b)`)
	searchNoiseRe   = regexp.MustCompile(`(?i)\b(?:je\s+cherche|je\s+recherche|je\s+veux\s+acheter|je\s+voudrais\s+acheter|avez[- ]vous|vous\s+avez|tu\s+as|as[- ]tu|où\s+trouver|ou\s+trouver|combien\s+coûte|combien\s+coute|combien|looking\s+for|do\s+you\s+have|ça|ca|cela|ceci|cette|cet|ces|ce|this|un|une|des|le|la|les|svp|stp|s'il\s+vous\s+plaît)\b|[?!.,;:«»"]`)
)

// searchWords is what a caption says beyond "do you have this?".
func searchWords(caption string) string {
	words := strings.Join(strings.Fields(searchNoiseRe.ReplaceAllString(caption, " ")), " ")
	if len([]rune(words)) < 3 {
		return ""
	}
	return words
}

// photoAsks decides what to do with a first photo: sell (handled by publishing), seek, or ask.
func photoAsks(caption string) (sells, seeks bool) {
	f := publishing.Parse(caption)
	switch {
	case captionSeeksRe.MatchString(caption):
		return false, true
	case f.Price > 0 || f.Quantity > 0 || captionSellsRe.MatchString(caption):
		return true, false
	}
	return false, false
}

func (p *ConversationProcessor) askPhotoPurpose(cx *domain.ConversationContext) *ProcessResult {
	return p.publishReply(cx, tr(cx.Language,
		"I got your photo. What would you like to do?\n1. Publish it (sell)\n2. Search for something like it",
		"J’ai bien reçu votre photo. Que voulez-vous faire ?\n1. Publier un article (vendre)\n2. Rechercher par photo (trouver ceci)"),
		tr(cx.Language, "1. Publish", "1. Publier"), tr(cx.Language, "2. Search", "2. Rechercher"))
}

// searchByPhoto turns a photo into an ordinary search. When there are words for it (from the caption or from the
// describer) the message is rewritten into a search and left to the normal pipeline (handled=false); otherwise the
// person is asked what it is.
func (p *ConversationProcessor) searchByPhoto(ctx context.Context, cx *domain.ConversationContext, req *ProcessRequest, photoURL, caption string) (*ProcessResult, bool) {
	words := searchWords(caption)
	if words == "" && p.describer != nil && photoURL != "" {
		if described, err := p.describer.Describe(ctx, photoURL); err == nil {
			words = searchWords(described)
		}
	}
	if words != "" {
		cx.Publishing = nil
		req.MessageText = tr(cx.Language, "I am looking for ", "je cherche ") + words
		return nil, false
	}
	cx.Publishing = &domain.ChatPublishing{Step: pubDescribe, Photos: []string{photoURL}, UpdatedAt: nowUnix()}
	return p.publishReply(cx, tr(cx.Language,
		"Tell me in a few words what is on the photo (for example “red school bag”), and I will search.",
		"Dites-moi en quelques mots ce qu’on voit sur la photo (par exemple « sac d’école rouge ») et je cherche.")), true
}
