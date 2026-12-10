package conversation

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/trezutil/trezutil/internal/domain"
)

// Price alerts from the conversation: "préviens-moi quand ciment est à moins de 10 $", "mes alertes",
// "supprimer alerte 2".

// AutomationDesk is the automation service as the chat uses it.
type AutomationDesk interface {
	Create(ctx context.Context, userID string, a domain.Automation) (*domain.Automation, error)
	Mine(ctx context.Context, userID string) ([]domain.Automation, error)
	Delete(ctx context.Context, userID, id string) error
}

// WithAutomations lets people set price alerts by writing.
func (p *ConversationProcessor) WithAutomations(desk AutomationDesk) *ConversationProcessor {
	p.automations = desk
	return p
}

var (
	alertAskRe    = regexp.MustCompile(`(?i)^\s*(?:pr[ée]v(?:ien[sd]|enez)(?:[- ]moi)?|alerte(?:[- ]moi)?|avertis(?:[- ]moi)?)\s+(?:quand|si|d[èe]s\s+que|pour)?\s*(.+?)\s+(?:(?:est|sera|co[ûu]te)\s+)?(?:[àa]\s+)?(?:moins\s+de|sous|en\s+dessous\s+de|maximum|max)\s+(\d+(?:[.,]\d{1,2})?)\s*(\$|usd|dollars?|fc|cdf|francs?)\s*[.!]*$`)
	alertListRe   = regexp.MustCompile(`(?i)^\s*mes\s+alertes\s*[.!?]*$`)
	alertDeleteRe = regexp.MustCompile(`(?i)^\s*(?:supprimer?|retirer?|arr[êe]ter?)\s+(?:l['’])?alerte\s+(\d{1,2})\s*[.!]*$`)
)

func (p *ConversationProcessor) alertReply(cx *domain.ConversationContext, text string) *ProcessResult {
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "automation"
	return &ProcessResult{Response: resp}
}

func alertLine(i int, a domain.Automation) string {
	switch a.Kind {
	case domain.AutomationPriceAlert:
		return fmt.Sprintf("%d. %s à moins de %s", i, a.Params.Query, foodMoney(a.Params.MaxMinor, a.Params.Currency))
	case domain.AutomationStockAlert:
		return fmt.Sprintf("%d. Stock bas (%d ou moins)", i, a.Params.Threshold)
	}
	return fmt.Sprintf("%d. Menu remis en vente à %d h", i, a.Params.Hour)
}

func (p *ConversationProcessor) automationChat(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.automations == nil || !req.Actor.IsAuthenticated() {
		return nil, false
	}
	text := strings.TrimSpace(req.MessageText)
	answer := func(r *ProcessResult) (*ProcessResult, bool) {
		r.ConversationID = conv.ID
		return r, true
	}
	userID := req.Actor.ID
	if m := alertAskRe.FindStringSubmatch(text); m != nil {
		amount, err := strconv.ParseFloat(strings.Replace(m[2], ",", ".", 1), 64)
		if err != nil {
			return nil, false
		}
		currency := "USD"
		if c := strings.ToLower(m[3]); strings.HasPrefix(c, "f") || c == "cdf" {
			currency = "CDF"
		}
		a, err := p.automations.Create(ctx, userID, domain.Automation{Kind: domain.AutomationPriceAlert,
			Params: domain.AutomationParams{Query: strings.TrimSpace(m[1]), MaxMinor: int64(amount*100 + 0.5), Currency: currency}})
		if err != nil {
			return answer(p.alertReply(cx, tr(cx.Language, "I could not set that alert: ", "Je n’ai pas pu créer cette alerte : ")+strings.TrimPrefix(err.Error(), domain.ErrInvalidAutomation.Error()+": ")))
		}
		return answer(p.alertReply(cx, fmt.Sprintf(tr(cx.Language,
			"🔔 Alert set: %s under %s. I will write to you here. “mes alertes” to see them.",
			"🔔 Alerte créée : %s à moins de %s. Je vous écris ici dès que je trouve. « mes alertes » pour les voir."),
			a.Params.Query, foodMoney(a.Params.MaxMinor, a.Params.Currency))))
	}
	listing, deleting := alertListRe.MatchString(text), alertDeleteRe.FindStringSubmatch(text)
	if !listing && deleting == nil {
		return nil, false
	}
	mine, err := p.automations.Mine(ctx, userID)
	if err != nil {
		return answer(p.alertReply(cx, tr(cx.Language, "I could not read your alerts.", "Je n’ai pas pu lire vos alertes.")))
	}
	if deleting != nil {
		n, _ := strconv.Atoi(deleting[1])
		if n < 1 || n > len(mine) {
			return answer(p.alertReply(cx, tr(cx.Language, "There is no alert with that number.", "Aucune alerte ne porte ce numéro.")))
		}
		if err := p.automations.Delete(ctx, userID, mine[n-1].ID); err != nil {
			return answer(p.alertReply(cx, tr(cx.Language, "I could not remove it.", "Je n’ai pas pu la supprimer.")))
		}
		return answer(p.alertReply(cx, tr(cx.Language, "Removed.", "Supprimée.")))
	}
	if len(mine) == 0 {
		return answer(p.alertReply(cx, tr(cx.Language, "You have no alert. Write for example: “préviens-moi quand ciment est à moins de 10 $”.",
			"Vous n’avez aucune alerte. Écrivez par exemple : « préviens-moi quand ciment est à moins de 10 $ ».")))
	}
	lines := make([]string, 0, len(mine))
	for i, a := range mine {
		lines = append(lines, alertLine(i+1, a))
	}
	return answer(p.alertReply(cx, tr(cx.Language, "Your alerts:\n", "Vos alertes :\n")+strings.Join(lines, "\n")+
		tr(cx.Language, "\n“supprimer alerte 1” to remove one.", "\n« supprimer alerte 1 » pour en retirer une.")))
}
