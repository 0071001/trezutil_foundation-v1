package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

type handlerTestService struct {
	verifyErr   error
	processResp *domain.ConversationResponse
	processErr  error
}

func (f *handlerTestService) VerifyWebhook(body []byte, signature string) error {
	return f.verifyErr
}

func (f *handlerTestService) ProcessWebhook(ctx context.Context, channel domain.Channel, senderPhone string, conversationExternalID string, wabaID string, messages []domain.Message) (*domain.ConversationResponse, error) {
	return f.processResp, f.processErr
}

type storeForHandler struct {
	conversations map[string]*domain.Conversation
	created       []*domain.Conversation
	findErr       error
	createErr     error
}

func (m *storeForHandler) Create(ctx context.Context, conversation *domain.Conversation) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.created = append(m.created, conversation)
	m.conversations[conversation.ExternalID] = conversation
	return nil
}

func (m *storeForHandler) FindByID(ctx context.Context, id string) (*domain.Conversation, error) {
	return nil, nil
}

func (m *storeForHandler) FindByChannelExternalID(ctx context.Context, channel domain.Channel, externalID string) (*domain.Conversation, error) {
	if m.findErr != nil {
		return nil, m.findErr
	}
	c, ok := m.conversations[externalID]
	if !ok {
		return nil, nil
	}
	return c, nil
}

func (m *storeForHandler) Update(ctx context.Context, conversation *domain.Conversation) error {
	return nil
}

type userRepoForHandler struct {
	user *domain.User
	err  error
}

func (m *userRepoForHandler) FindByID(ctx context.Context, id string) (*domain.User, error) {
	return nil, nil
}
func (m *userRepoForHandler) FindByPhone(ctx context.Context, phone string) (*domain.User, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.user, nil
}
func (m *userRepoForHandler) Create(ctx context.Context, user *domain.User) error { return nil }
func (m *userRepoForHandler) Update(ctx context.Context, user *domain.User) error { return nil }
func (m *userRepoForHandler) AssignRole(ctx context.Context, userID string, role domain.Role) error {
	return nil
}
func (m *userRepoForHandler) RemoveRole(ctx context.Context, userID string, role domain.Role) error {
	return nil
}
func (m *userRepoForHandler) GetUserRoles(ctx context.Context, userID string) ([]domain.Role, error) {
	return []domain.Role{}, nil
}
func (m *userRepoForHandler) HasRole(ctx context.Context, userID string, role domain.Role) (bool, error) {
	return false, nil
}

func makeHMAC(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func newHandlerTest(t *testing.T) (*WhatsappHandler, *domain.ConversationResponse) {
	t.Helper()
	resp := domain.NewConversationResponse("", "en")
	svc := &handlerTestService{
		processResp: resp,
	}
	adapter := whatsappinfra.NewAdapter(whatsappinfra.Config{WebhookSecret: "test-secret"})
	h := NewWhatsappHandler(svc, adapter)
	return h, resp
}

func TestWebhookH_VerificationFails(t *testing.T) {
	svc := &handlerTestService{verifyErr: errors.New("invalid signature")}
	adapter := whatsappinfra.NewAdapter(whatsappinfra.Config{})
	h := NewWhatsappHandler(svc, adapter)

	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[],"contacts":[],"conversations":[]}}]}]}`)
	wrongSig := makeHMAC("wrong-secret", body)

	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", wrongSig)
	w := httptest.NewRecorder()

	h.WebhookH(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestWebhookH_InvalidPayload(t *testing.T) {
	h, _ := newHandlerTest(t)

	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader([]byte("not json")))
	req.Header.Set("X-Hub-Signature-256", "sha256=valid")
	w := httptest.NewRecorder()

	h.WebhookH(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestWebhookH_ProcessingError(t *testing.T) {
	svc := &handlerTestService{verifyErr: nil, processErr: errors.New("processing failed")}
	adapter := whatsappinfra.NewAdapter(whatsappinfra.Config{WebhookSecret: "test-secret"})
	h := NewWhatsappHandler(svc, adapter)

	payload := whatsappinfra.ProviderPayload{
		Entry: []whatsappinfra.ProviderEntry{
			{ID: "waba-123", Changes: []whatsappinfra.ProviderChange{
				{Value: whatsappinfra.ProviderValue{
					Messages: []whatsappinfra.ProviderMessage{
						{ID: "msg-1", From: "+243000000000", Timestamp: "2024-01-01T00:00:00Z", Type: "text", Text: &whatsappinfra.ProviderText{Body: "hello"}},
					},
				}},
			}},
		},
	}
	body, _ := json.Marshal(payload)
	sig := makeHMAC("test-secret", body)

	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", sig)
	w := httptest.NewRecorder()

	h.WebhookH(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", w.Code)
	}
}

func TestWebhookH_Success(t *testing.T) {
	h, _ := newHandlerTest(t)

	payload := whatsappinfra.ProviderPayload{
		Entry: []whatsappinfra.ProviderEntry{
			{ID: "waba-123", Changes: []whatsappinfra.ProviderChange{
				{Value: whatsappinfra.ProviderValue{
					Messages: []whatsappinfra.ProviderMessage{
						{ID: "msg-1", From: "+243000000000", Timestamp: "2024-01-01T00:00:00Z", Type: "text", Text: &whatsappinfra.ProviderText{Body: "hello"}},
					},
				}},
			}},
		},
	}
	body, _ := json.Marshal(payload)
	sig := makeHMAC("test-secret", body)

	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", sig)
	w := httptest.NewRecorder()

	h.WebhookH(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestWebhookH_EmptyMessages(t *testing.T) {
	h, _ := newHandlerTest(t)

	payload := whatsappinfra.ProviderPayload{
		Entry: []whatsappinfra.ProviderEntry{
			{ID: "waba-123", Changes: []whatsappinfra.ProviderChange{
				{Value: whatsappinfra.ProviderValue{
					Messages: []whatsappinfra.ProviderMessage{},
				}},
			}},
		},
	}
	body, _ := json.Marshal(payload)
	sig := makeHMAC("test-secret", body)

	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", sig)
	w := httptest.NewRecorder()

	h.WebhookH(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestWebhookH_MultipleConversations(t *testing.T) {
	h, _ := newHandlerTest(t)

	payload := whatsappinfra.ProviderPayload{
		Entry: []whatsappinfra.ProviderEntry{
			{ID: "waba-123", Changes: []whatsappinfra.ProviderChange{
				{Value: whatsappinfra.ProviderValue{
					Messages: []whatsappinfra.ProviderMessage{
						{ID: "msg-1", From: "+243000000000", Timestamp: "2024-01-01T00:00:00Z", Type: "text", Text: &whatsappinfra.ProviderText{Body: "hello"}},
					},
				}},
			}},
			{ID: "waba-123", Changes: []whatsappinfra.ProviderChange{
				{Value: whatsappinfra.ProviderValue{
					Messages: []whatsappinfra.ProviderMessage{
						{ID: "msg-2", From: "+243000000001", Timestamp: "2024-01-01T00:00:01Z", Type: "text", Text: &whatsappinfra.ProviderText{Body: "hi"}},
					},
				}},
			}},
		},
	}
	body, _ := json.Marshal(payload)
	sig := makeHMAC("test-secret", body)

	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", sig)
	w := httptest.NewRecorder()

	h.WebhookH(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestAggregateConversationResponses_Single(t *testing.T) {
	r := domain.NewConversationResponse("hello", "en")
	got := aggregateConversationResponses([]*domain.ConversationResponse{r})
	if got.Text != "hello" {
		t.Errorf("expected 'hello', got '%s'", got.Text)
	}
}

func TestAggregateConversationResponses_Multiple(t *testing.T) {
	r1 := domain.NewConversationResponse("hello", "en")
	r2 := domain.NewConversationResponse("world", "fr")
	r2.Metadata = map[string]interface{}{"key": "value"}
	got := aggregateConversationResponses([]*domain.ConversationResponse{r1, r2})
	if got.Text != "hello world" {
		t.Errorf("expected 'hello world', got '%s'", got.Text)
	}
	if got.Language != "en" {
		t.Errorf("expected 'en', got '%s'", got.Language)
	}
	if got.Metadata == nil || got.Metadata["key"] != "value" {
		t.Error("expected metadata from second response")
	}
}

// recordingService verifies with the real adapter and records what reaches processing.
type recordingService struct {
	adapter *whatsappinfra.Adapter
	waba    []string
	sender  []string
	texts   []string
}

func (s *recordingService) VerifyWebhook(body []byte, signature string) error {
	return s.adapter.VerifyWebhookSignature(body, signature)
}

func (s *recordingService) ProcessWebhook(ctx context.Context, channel domain.Channel, senderPhone string, conversationExternalID string, wabaID string, messages []domain.Message) (*domain.ConversationResponse, error) {
	s.waba = append(s.waba, wabaID)
	s.sender = append(s.sender, senderPhone)
	for _, m := range messages {
		s.texts = append(s.texts, m.Content.Text)
	}
	return domain.NewConversationResponse("ok", "fr"), nil
}

// A webhook as Meta documents it (and as a Kapso "meta" webhook is meant to forward it).
const metaWebhookBody = `{"object":"whatsapp_business_account","entry":[{"id":"102290129340398","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"display_phone_number":"15550783881","phone_number_id":"106540352242922"},"contacts":[{"profile":{"name":"Test"},"wa_id":"243800000000"}],"messages":[{"from":"243800000000","id":"wamid.TEST","timestamp":"1790000000","type":"text","text":{"body":"bonjour"}}]}}]}]}`

func postWebhook(config whatsappinfra.Config, headers map[string]string) (*recordingService, int) {
	adapter := whatsappinfra.NewAdapter(config)
	svc := &recordingService{adapter: adapter}
	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader([]byte(metaWebhookBody)))
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	NewWhatsappHandler(svc, adapter).WebhookH(w, req)
	return svc, w.Code
}

func TestWebhookH_MetaPayloadCarriesAccountID(t *testing.T) {
	signature := "sha256=" + makeHMAC("meta-secret", []byte(metaWebhookBody))
	svc, code := postWebhook(whatsappinfra.Config{WebhookSecret: "meta-secret"},
		map[string]string{"X-Hub-Signature-256": signature})

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if len(svc.waba) != 1 || svc.waba[0] != "102290129340398" {
		t.Errorf("expected the entry id as account ID, got %q", svc.waba)
	}
	if len(svc.sender) != 1 || svc.sender[0] != "243800000000" {
		t.Errorf("unexpected sender %q", svc.sender)
	}
	if len(svc.texts) != 1 || svc.texts[0] != "bonjour" {
		t.Errorf("unexpected messages %q", svc.texts)
	}
}

func TestWebhookH_Signatures(t *testing.T) {
	body := []byte(metaWebhookBody)
	meta := makeHMAC("meta-secret", body)
	kapso := makeHMAC("kapso-secret", body)
	both := whatsappinfra.Config{WebhookSecret: "meta-secret", KapsoWebhookSecret: "kapso-secret"}
	kapsoOnly := whatsappinfra.Config{KapsoWebhookSecret: "kapso-secret"}
	metaOnly := whatsappinfra.Config{WebhookSecret: "meta-secret"}

	cases := []struct {
		name    string
		config  whatsappinfra.Config
		headers map[string]string
		want    int
	}{
		{"kapso, only secret configured", kapsoOnly, map[string]string{"X-Webhook-Signature": kapso}, http.StatusOK},
		{"kapso, both configured", both, map[string]string{"X-Webhook-Signature": kapso}, http.StatusOK},
		{"meta, both configured", both, map[string]string{"X-Hub-Signature-256": "sha256=" + meta}, http.StatusOK},
		{"kapso header wins over a foreign meta header", kapsoOnly,
			map[string]string{"X-Webhook-Signature": kapso, "X-Hub-Signature-256": "sha256=" + makeHMAC("other", body)}, http.StatusOK},
		{"kapso, wrong secret", kapsoOnly, map[string]string{"X-Webhook-Signature": makeHMAC("other", body)}, http.StatusUnauthorized},
		{"kapso, secret not configured", metaOnly, map[string]string{"X-Webhook-Signature": kapso}, http.StatusUnauthorized},
		{"no signature", both, nil, http.StatusUnauthorized},
		{"nothing configured, signed with an empty key", whatsappinfra.Config{},
			map[string]string{"X-Webhook-Signature": makeHMAC("", body)}, http.StatusUnauthorized},
		{"one secret unset, signed with an empty key", kapsoOnly,
			map[string]string{"X-Hub-Signature-256": "sha256=" + makeHMAC("", body)}, http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, code := postWebhook(c.config, c.headers)
			if code != c.want {
				t.Fatalf("expected %d, got %d", c.want, code)
			}
			if c.want != http.StatusOK && len(svc.waba) != 0 {
				t.Error("a rejected webhook must not be processed")
			}
		})
	}
}

type contextService struct {
	recordingService
	ctxErr error
}

func (s *contextService) ProcessWebhook(ctx context.Context, channel domain.Channel, senderPhone string, conversationExternalID string, wabaID string, messages []domain.Message) (*domain.ConversationResponse, error) {
	s.ctxErr = ctx.Err()
	return s.recordingService.ProcessWebhook(ctx, channel, senderPhone, conversationExternalID, wabaID, messages)
}

func TestWebhookH_FinishesWhenTheProviderStopsWaiting(t *testing.T) {
	adapter := whatsappinfra.NewAdapter(whatsappinfra.Config{KapsoWebhookSecret: "kapso-secret"})
	svc := &contextService{recordingService: recordingService{adapter: adapter}}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader([]byte(metaWebhookBody))).WithContext(gone)
	req.Header.Set("X-Webhook-Signature", makeHMAC("kapso-secret", []byte(metaWebhookBody)))

	NewWhatsappHandler(svc, adapter).WebhookH(httptest.NewRecorder(), req)

	if len(svc.texts) != 1 || svc.ctxErr != nil {
		t.Errorf("expected the message to be processed on a live context, got %d message(s), ctx error %v", len(svc.texts), svc.ctxErr)
	}
}

// A signed message older than the inbox remembers cannot be told from a replay: it is dropped, recent ones stay.
func TestFreshMessagesDropsWhatIsTooOldToBeDeduplicated(t *testing.T) {
	now := int64(1_900_000_000)
	in := []domain.Message{
		{IdempotencyKey: "recent", CreatedAt: now - 60},
		{IdempotencyKey: "week-old-retry", CreatedAt: now - 7*24*3600},
		{IdempotencyKey: "replayed-capture", CreatedAt: now - 40*24*3600},
		{IdempotencyKey: "no-timestamp"},
	}
	got := freshMessages(in, now)
	var keys []string
	for _, m := range got {
		keys = append(keys, m.IdempotencyKey)
	}
	want := []string{"recent", "week-old-retry", "no-timestamp"}
	if len(keys) != len(want) {
		t.Fatalf("got %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("got %v, want %v", keys, want)
		}
	}
}

// The recorded webhook bodies in this package carry fixed times (2024-01-01 and around 1790000000): judge their age
// from the earliest, so none of them is "too old"; the age rule has its own test with an explicit clock.
func init() { webhookClock = func() time.Time { return time.Unix(1_704_067_230, 0) } }
