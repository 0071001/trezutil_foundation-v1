// Package chatclient pays orders for a conversation through the payment
// service's own API, as the customer: its access rules, idempotency, ledger and
// provider stay the only ones.
package chatclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// Client implements domain.ChatPaymentGateway.
type Client struct {
	baseURL string
	tokens  domain.TokenService
	http    *http.Client
}

// New creates a client of the payment service at baseURL. tokens signs the
// short-lived access token each call is made with, for a person the channel has
// already identified.
func New(baseURL string, tokens domain.TokenService) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), tokens: tokens, http: &http.Client{Timeout: 45 * time.Second}}
}

type answer struct {
	PaymentID    string                 `json:"payment_id"`
	Status       string                 `json:"status"`
	ClientAction map[string]interface{} `json:"client_action"`
	Error        struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Start asks for a mobile money payment of the order.
func (c *Client) Start(ctx context.Context, o domain.ChatPaymentOrder) (domain.ChatPayment, error) {
	short := o.OrderID
	if len(short) > 8 {
		short = short[:8]
	}
	return c.call(ctx, o.UserID, http.MethodPost, "/api/v1/payments?organization_id="+url.QueryEscape(o.OrganizationID), map[string]interface{}{
		"order_id":            o.OrderID,
		"amount_minor":        o.Amount.AmountMinor,
		"currency":            o.Amount.Currency,
		"payment_method_type": string(domain.PaymentMethodMobileMoney),
		"payment_method_id":   o.Network,
		"idempotency_key":     o.IdempotencyKey,
		"metadata": map[string]string{
			"phone": o.Phone, "first_name": o.FirstName, "last_name": o.LastName, "email": o.Email,
			"reference": o.OrderID, "description": "Trezutil " + short,
		},
	})
}

// Status reads a payment back; the payment service asks the provider.
func (c *Client) Status(ctx context.Context, userID, organizationID, paymentID string) (domain.ChatPayment, error) {
	return c.call(ctx, userID, http.MethodGet,
		"/api/v1/payments/"+url.PathEscape(paymentID)+"/status?organization_id="+url.QueryEscape(organizationID), nil)
}

func (c *Client) call(ctx context.Context, userID, method, path string, body interface{}) (domain.ChatPayment, error) {
	token, err := c.tokens.IssueAccessToken(userID, []domain.Role{domain.RoleCustomer})
	if err != nil {
		return domain.ChatPayment{}, fmt.Errorf("payment token: %w", err)
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return domain.ChatPayment{}, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return domain.ChatPayment{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return domain.ChatPayment{}, fmt.Errorf("payment service: %w", err)
	}
	defer resp.Body.Close()
	var out answer
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&out)
	if resp.StatusCode >= 300 {
		switch out.Error.Code {
		case "ORDER_NOT_PAYABLE":
			return domain.ChatPayment{}, domain.ErrOrderNotPayable
		case "PAYMENT_PROVIDER_UNAVAILABLE":
			return domain.ChatPayment{}, domain.ErrNoProvidersAvailable
		}
		return domain.ChatPayment{}, fmt.Errorf("payment service: status %d %s", resp.StatusCode, out.Error.Code)
	}
	if decodeErr != nil || out.PaymentID == "" || out.Status == "" {
		return domain.ChatPayment{}, fmt.Errorf("payment service: unreadable answer")
	}
	text := func(key string) string {
		s, _ := out.ClientAction[key].(string)
		return s
	}
	return domain.ChatPayment{ID: out.PaymentID, Status: domain.PaymentStatus(strings.ToLower(out.Status)),
		Instructions: text("instructions"), Charged: text("charged_amount"), Fee: text("fee_amount")}, nil
}
