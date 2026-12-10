package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/trezutil/trezutil/internal/application/automation"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// AutomationHandler serves /api/v1/automations: a signed-in person's rules. Rights are checked by the service.
type AutomationHandler struct{ svc *automation.Service }

// NewAutomationHandler creates the handler.
func NewAutomationHandler(svc *automation.Service) *AutomationHandler {
	return &AutomationHandler{svc: svc}
}

// Register adds the routes.
func (h *AutomationHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/automations", h.list)
	mux.HandleFunc("POST /api/v1/automations", h.create)
	mux.HandleFunc("POST /api/v1/automations/{id}/active", h.setActive)
	mux.HandleFunc("DELETE /api/v1/automations/{id}", h.remove)
}

func automationJSON(a domain.Automation) map[string]interface{} {
	out := map[string]interface{}{"id": a.ID, "kind": a.Kind, "organization_id": a.OrganizationID, "params": a.Params, "active": a.Active,
		"created_at": a.CreatedAt.Format(time.RFC3339)}
	if a.LastFiredAt != nil {
		out["last_fired_at"] = a.LastFiredAt.Format(time.RFC3339)
	}
	return out
}

func (h *AutomationHandler) fail(w http.ResponseWriter, err error) {
	reply := func(status int, code, message string) {
		writeJSON(w, ErrorResponse{Error: Error{Code: code, Message: message}}, status)
	}
	switch {
	case errors.Is(err, domain.ErrInsufficientPermissions):
		reply(http.StatusForbidden, "FORBIDDEN", "Insufficient permissions")
	case errors.Is(err, domain.ErrAutomationNotFound):
		reply(http.StatusNotFound, "AUTOMATION_NOT_FOUND", "Automation not found")
	case errors.Is(err, domain.ErrRestaurantNotFound):
		reply(http.StatusNotFound, "RESTAURANT_NOT_FOUND", "Restaurant not found")
	case errors.Is(err, domain.ErrInvalidAutomation):
		reply(http.StatusBadRequest, "INVALID_REQUEST", err.Error())
	default:
		writeFailure(w, "AUTOMATION_FAILED", err)
	}
}

func (h *AutomationHandler) list(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Mine(r.Context(), userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]map[string]interface{}, 0, len(list))
	for _, a := range list {
		items = append(items, automationJSON(a))
	}
	writeJSON(w, map[string]interface{}{"automations": items}, http.StatusOK)
}

func (h *AutomationHandler) create(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Kind           string                  `json:"kind"`
		OrganizationID string                  `json:"organization_id"`
		Params         domain.AutomationParams `json:"params"`
	}
	if err := readJSONBody(r, &req); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	a, err := h.svc.Create(r.Context(), userID, domain.Automation{Kind: req.Kind, OrganizationID: req.OrganizationID, Params: req.Params})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, automationJSON(*a), http.StatusCreated)
}

func (h *AutomationHandler) setActive(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Active bool `json:"active"`
	}
	if err := readJSONBody(r, &req); err != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
		return
	}
	if err := h.svc.SetActive(r.Context(), userID, r.PathValue("id"), req.Active); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AutomationHandler) remove(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), userID, r.PathValue("id")); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
