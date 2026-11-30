package chatclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

func TestClient(t *testing.T) {
	tokens := domain.NewJWTTokenService(domain.JWTConfig{SecretKey: strings.Repeat("k", 40), Issuer: "trezutil", Audience: "trezutil-api", AccessTokenTTL: time.Minute})
	var status int
	var answer, sent, asker string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asker, _ = tokens.ValidateAccessToken(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		body, _ := io.ReadAll(r.Body)
		sent = r.Method + " " + r.URL.String() + " " + string(body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	client := New(server.URL, tokens)
	order := domain.ChatPaymentOrder{UserID: "user-1", OrganizationID: "org-1", OrderID: "order-123456789", Amount: domain.NewMoney(4000, "USD"),
		Network: "airtel_cd", Phone: "+243970000000", FirstName: "A", LastName: "B", Email: "a@b.cd", IdempotencyKey: "wa-order-0"}

	status, answer = http.StatusCreated, `{"payment_id":"p1","status":"pending","client_action":{"instructions":"Composez *501#","charged_amount":"41.00","fee_amount":"1.00"}}`
	payment, err := client.Start(context.Background(), order)
	if err != nil || payment.ID != "p1" || payment.Status != domain.PaymentStatusPending || payment.Instructions != "Composez *501#" || payment.Fee != "1.00" {
		t.Fatalf("start: %+v %v", payment, err)
	}
	if asker != "user-1" {
		t.Errorf("the call is made as the customer, got %q", asker)
	}
	for _, want := range []string{"POST /api/v1/payments?organization_id=org-1", `"amount_minor":4000`, `"payment_method_type":"MOBILE_MONEY"`, `"payment_method_id":"airtel_cd"`, `"idempotency_key":"wa-order-0"`, `"phone":"+243970000000"`} {
		if !strings.Contains(sent, want) {
			t.Errorf("request lacks %s: %s", want, sent)
		}
	}

	status, answer = http.StatusOK, `{"payment_id":"p1","status":"captured"}`
	if payment, err := client.Status(context.Background(), "user-1", "org-1", "p1"); err != nil || !payment.Paid() {
		t.Errorf("status: %+v %v", payment, err)
	}
	for code, want := range map[string]error{"ORDER_NOT_PAYABLE": domain.ErrOrderNotPayable, "PAYMENT_PROVIDER_UNAVAILABLE": domain.ErrNoProvidersAvailable} {
		status, answer = http.StatusConflict, `{"error":{"code":"`+code+`"}}`
		if _, err := client.Start(context.Background(), order); !errors.Is(err, want) {
			t.Errorf("%s: got %v", code, err)
		}
	}
	status, answer = http.StatusBadGateway, `oops`
	if _, err := client.Start(context.Background(), order); err == nil {
		t.Error("an unreadable failure is an error")
	}
}
