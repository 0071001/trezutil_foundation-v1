package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// conversationClaimer is implemented by conversation.ProcessorService.
type conversationClaimer interface {
	ClaimConversation(ctx context.Context, req *conversation.ClaimRequest) (string, string, *conversation.ProcessConversationResponse, error)
}

// HandleClaimConversation handles POST /api/v1/conversations/claim, signed in:
//
//	{"sender_external_id": "…", "conversation_id": "…"?, "locale": "fr"?}
//	→ 200 {"conversation_id": "…", "status": "claimed"|"already_owned", "reply": <as POST /conversations/message>?}
//
// It attaches the web conversation a visitor held to their account, with its messages and context. The proof is the
// thread's channel identity, which only their browser has; a conversation id alone attaches nothing. "reply" is the
// request that sign-in interrupted, put back (a confirmation to approve, never something already done). 404: no such
// conversation; 403: it belongs to another account. Repeating the call changes nothing.
func (h *ConversationHandler) HandleClaimConversation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := auth.RequireUser(w, r); !ok {
		return
	}
	claimer, ok := h.useCases.(conversationClaimer)
	if !ok {
		writeJSON(w, ErrorResponse{Error: Error{Code: "NOT_AVAILABLE", Message: "Conversations cannot be attached here"}}, http.StatusServiceUnavailable)
		return
	}
	var req struct {
		SenderExternalID string `json:"sender_external_id"`
		ConversationID   string `json:"conversation_id"`
		Locale           string `json:"locale"`
	}
	if err := readJSONBody(r, &req); err != nil || req.SenderExternalID == "" || len(req.SenderExternalID) > 255 {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "sender_external_id is required"}}, http.StatusBadRequest)
		return
	}
	id, status, reply, err := claimer.ClaimConversation(r.Context(), &conversation.ClaimRequest{
		SenderExternalID: req.SenderExternalID, ConversationID: req.ConversationID, Locale: req.Locale, Actor: principalActor(r),
	})
	switch {
	case errors.Is(err, conversation.ErrConversationNotFound):
		writeJSON(w, ErrorResponse{Error: Error{Code: "NOT_FOUND", Message: "Conversation not found"}}, http.StatusNotFound)
		return
	case errors.Is(err, domain.ErrConversationForbidden):
		writeJSON(w, ErrorResponse{Error: Error{Code: "FORBIDDEN", Message: "This conversation belongs to another user"}}, http.StatusForbidden)
		return
	case err != nil:
		h.logger.Error().Err(err).Msg("Failed to attach a conversation")
		writeJSON(w, ErrorResponse{Error: Error{Code: "CLAIM_FAILED", Message: "The conversation could not be attached"}}, http.StatusInternalServerError)
		return
	}
	out := map[string]interface{}{"conversation_id": id, "status": status}
	if reply != nil {
		out["reply"] = reply
	}
	writeJSON(w, out, http.StatusOK)
}
