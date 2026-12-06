package domain

import (
	"fmt"
	"strings"
)

type AIIntent struct {
	Intent      CommerceActionType
	Parameters  map[string]interface{}
	Confidence  float64
	Explanation string
}

func NewAIIntent() *AIIntent {
	return &AIIntent{
		Parameters: make(map[string]interface{}),
		Confidence: 0.0,
	}
}

func (i *AIIntent) Validate() error {
	if i.Intent == "" {
		return fmt.Errorf("intent is required")
	}
	if !i.IsAllowlisted() {
		return fmt.Errorf("intent %s is not in the AI action allowlist", i.Intent)
	}
	if i.Confidence < 0 || i.Confidence > 1 {
		return fmt.Errorf("confidence must be between 0 and 1")
	}
	if i.HasUntrustedFields() {
		return fmt.Errorf("AI intent contains untrusted sensitive fields")
	}
	return nil
}

func (i *AIIntent) IsAllowlisted() bool {
	for _, a := range AIAcceptedActions {
		if a == i.Intent {
			return true
		}
	}
	return false
}

func (i *AIIntent) ConfidenceOK(threshold float64) bool {
	return i.Confidence >= threshold
}

// HasUntrustedFields reports whether the model put an identity, role or confirmation field in its parameters, at any
// depth and however it is spelled (user_id, userId, User-ID, "user id"). Those are decided by the server from the
// verified session, never taken from model output.
func (i *AIIntent) HasUntrustedFields() bool {
	return hasSensitiveKey(i.Parameters, 0)
}

func hasSensitiveKey(v interface{}, depth int) bool {
	if depth > 8 {
		return true // too deep to be a real parameter: refuse rather than scan forever
	}
	switch x := v.(type) {
	case map[string]interface{}:
		for k, inner := range x {
			if isSensitiveField(k) || hasSensitiveKey(inner, depth+1) {
				return true
			}
		}
	case []interface{}:
		for _, inner := range x {
			if hasSensitiveKey(inner, depth+1) {
				return true
			}
		}
	}
	return false
}

func isSensitiveField(field string) bool {
	sensitiveFields := map[string]bool{
		"actorid":           true,
		"tenantid":          true,
		"userid":            true,
		"organizationid":    true,
		"orgid":             true,
		"sellerid":          true,
		"customerid":        true,
		"role":              true,
		"roles":             true,
		"permissions":       true,
		"confirmationstate": true,
		"confirmed":         true,
		"secretref":         true,
	}
	return sensitiveFields[normaliseKey(field)]
}

// normaliseKey lower-cases a key and drops separators, so user_id, userId, User-ID and "user id" are one name.
func normaliseKey(field string) string {
	out := make([]rune, 0, len(field))
	for _, r := range strings.ToLower(field) {
		if r == '_' || r == '-' || r == ' ' || r == '.' {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

var AIAcceptedActions = []CommerceActionType{
	ActionSearchListings,
	ActionGetListing,
	ActionCompareListings,
	ActionSuggest,
	ActionCheckAvailability,
	ActionGetOrder,
	ActionGetReservation,
	ActionGetFulfillmentStatus,
	ActionGetDeliveryStatus,
	ActionCheckInventory,
	ActionGetPaymentStatus,
}

func AIActionRequiresConfirmation(actionType CommerceActionType) bool {
	switch actionType {
	case ActionCreateOrder, ActionCreateReservation, ActionCancelOrder,
		ActionCancelReservation, ActionModifyReservation,
		ActionInitiatePayment:
		return true
	default:
		return false
	}
}

func AIActionCategory(actionType CommerceActionType) ActionCategory {
	return actionType.GetCategory()
}

type AIOrchestratedResponse struct {
	Intent            *AIIntent
	AssistantMessage  *AssistantMessage
	ActionResult      *CommerceActionResult
	Action            *CommerceAction
	Confirmation      *ConfirmationRequest
	NeedsConfirmation bool
	Error             *AIOrchestratorError
}

type AssistantMessage struct {
	Text   string
	Locale string
}

type ConfirmationRequest struct {
	ActionID  string
	Summary   string
	Details   map[string]interface{}
	ExpiresAt int64
}

type AIOrchestratorError struct {
	Code    AIErrorCode
	Message string
}

func NewAIOrchestratedResponse() *AIOrchestratedResponse {
	return &AIOrchestratedResponse{
		AssistantMessage: &AssistantMessage{},
	}
}
