package whatsapp

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ProviderError is a refusal by the WhatsApp API. Code is Meta's error code when the body carries one (for example
// 132001: no such template in that language; 190: the access token is not valid; 131030: recipient not allowed).
// It never holds a credential.
type ProviderError struct {
	Status int
	Code   int
	Detail string
}

func newProviderError(status int, body []byte) *ProviderError {
	var envelope struct {
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &envelope)
	return &ProviderError{Status: status, Code: envelope.Error.Code, Detail: strings.TrimSpace(string(body))}
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("whatsapp send failed: status %d: %s", e.Status, e.Detail)
}

// ErrorCode is the short code kept with a failed delivery: Meta's error code, else the HTTP status.
func (e *ProviderError) ErrorCode() string {
	if e.Code != 0 {
		return strconv.Itoa(e.Code)
	}
	return "http_" + strconv.Itoa(e.Status)
}
