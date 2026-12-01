package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/api"
	"github.com/trezutil/trezutil/internal/application/commerce"
	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/application/identity"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/internal/infrastructure/google"
	"github.com/trezutil/trezutil/internal/infrastructure/google/googletest"
	"github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
	"github.com/trezutil/trezutil/packages/auth"
)

// Sign-in and conversation continuity on the real schema, over the real HTTP handlers and the real WhatsApp sender.
// Meta is played by a local server and Google by googletest: nothing here shows that a provider delivers or accepts
// anything for real.

// fakeMeta plays the WhatsApp Cloud API's send endpoint.
type fakeMeta struct {
	srv  *httptest.Server
	mode atomic.Value // "ok", "refuse", "slow"
	mu   sync.Mutex
	sent []fakeSent
}

type fakeSent struct{ ID, To, Code, Template, Language string }

// The sender gives up before the slow answer, and well after an ordinary one on a busy machine.
const (
	sendTimeout = 2 * time.Second
	slowAnswer  = 3 * time.Second
)

func newFakeMeta(t *testing.T) *fakeMeta {
	m := &fakeMeta{}
	m.mode.Store("ok")
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			To       string `json:"to"`
			Template struct {
				Name     string `json:"name"`
				Language struct {
					Code string `json:"code"`
				} `json:"language"`
				Components []struct {
					Parameters []struct {
						Text string `json:"text"`
					} `json:"parameters"`
				} `json:"components"`
			} `json:"template"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch m.mode.Load() {
		case "refuse":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"message":"Template name does not exist in the translation","code":132001}}`))
			return
		case "slow":
			time.Sleep(slowAnswer)
		}
		m.mu.Lock()
		s := fakeSent{ID: fmt.Sprintf("wamid.test-%d", len(m.sent)+1), To: body.To, Template: body.Template.Name, Language: body.Template.Language.Code}
		if len(body.Template.Components) == 2 {
			s.Code = body.Template.Components[0].Parameters[0].Text
		}
		m.sent = append(m.sent, s)
		m.mu.Unlock()
		_, _ = fmt.Fprintf(w, `{"messages":[{"id":%q,"message_status":"accepted"}]}`, s.ID)
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *fakeMeta) last(t *testing.T) fakeSent {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		t.Fatal("nothing was sent to WhatsApp")
	}
	return m.sent[len(m.sent)-1]
}

type authEnv struct {
	db     *TestDB
	meta   *fakeMeta
	google *googletest.Google
	tokens domain.TokenService
	now    *int64
}

func newAuthEnv(t *testing.T) *authEnv {
	t.Helper()
	db := NewTestDB(t)
	t.Cleanup(db.Close)
	db.Cleanup(t)
	ctx := context.Background()
	if _, err := db.DB.ExecContext(ctx, `INSERT INTO roles (name) VALUES ('customer'), ('seller'), ('admin') ON CONFLICT (name) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB.ExecContext(ctx, `TRUNCATE auth_otp_challenges, auth_used_nonces`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	return &authEnv{db: db, meta: newFakeMeta(t), google: googletest.New(t), now: &now,
		tokens: domain.NewJWTTokenService(domain.JWTConfig{SecretKey: "integration-secret-integration-secret", AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: time.Hour, Issuer: "trezutil", Audience: "trezutil"})}
}

// identity builds the service as identity-service wires it. Building it again is a restart: nothing is kept in memory.
func (e *authEnv) identity(t *testing.T) *identity.Service {
	t.Helper()
	users := postgres.NewUserRepository(e.db.DB)
	challenges := postgres.NewOTPChallengeRepository(e.db.DB)
	svc, err := identity.NewService(identity.Config{
		Users: users, Challenges: challenges, Tokens: e.tokens, Credentials: users,
		Sender: whatsapp.NewSender(whatsapp.SenderConfig{BaseURL: e.meta.srv.URL, PhoneNumberID: "PNID", AccessToken: "test-token",
			OTPTemplate: "trezutil_otp", OTPTemplateLang: "fr", Timeout: sendTimeout}),
		CodeSecret: "code-secret-for-the-integration-test", Logger: zerolog.Nop(), MaxPerHour: 50,
		Clock:  func() int64 { return atomic.LoadInt64(e.now) },
		Google: google.NewVerifier(googleClientID).WithJWKSURL(e.google.Server.URL), Identities: postgres.NewExternalIdentityRepository(e.db.DB),
		Deliveries: challenges, Nonces: challenges,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func (e *authEnv) signInByPhone(t *testing.T, svc *identity.Service, phone string) *identity.Session {
	t.Helper()
	id, _, err := svc.RequestOTP(context.Background(), phone)
	if err != nil {
		t.Fatalf("request a code for %q: %v", phone, err)
	}
	session, err := svc.VerifyOTP(context.Background(), id, e.meta.last(t).Code)
	if err != nil {
		t.Fatalf("verify the code for %q: %v", phone, err)
	}
	return session
}

func (e *authEnv) count(t *testing.T, query string, args ...interface{}) int {
	t.Helper()
	var n int
	if err := e.db.DB.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

func TestPhoneSignIn_OnTheRealSchema(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	svc := e.identity(t)

	// A number not yet registered, typed locally: an account is created under its E.164 form.
	first := e.signInByPhone(t, svc, "081 000 0301")
	if first.User.Phone != "+243810000301" || !first.User.HasRole(domain.RoleCustomer) {
		t.Fatalf("new account: %+v", first.User)
	}
	if sent := e.meta.last(t); sent.To != "243810000301" || sent.Template != "trezutil_otp" || sent.Language != "fr" || len(sent.Code) != 6 {
		t.Fatalf("what WhatsApp was asked to send: %+v", sent)
	}
	if uid, err := e.tokens.ValidateAccessToken(first.AccessToken); err != nil || uid != first.User.ID {
		t.Fatalf("session: %v", err)
	}
	if refreshed, err := svc.Refresh(ctx, first.RefreshToken); err != nil || refreshed.User.ID != first.User.ID {
		t.Fatalf("refresh: %v", err)
	}
	// The same number in every other form opens the same account: no duplicate.
	for _, form := range []string{"+243810000301", "243810000301", "00243 810 000 301", "810000301", "+243 (0) 810 000 301", "+2430810000301"} {
		if s := e.signInByPhone(t, svc, form); s.User.ID != first.User.ID {
			t.Fatalf("%q opened another account: %s", form, s.User.Phone)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM users`); n != 1 {
		t.Fatalf("accounts: %d", n)
	}
	// An international number.
	if s := e.signInByPhone(t, svc, "+33 6 12 34 56 78"); s.User.Phone != "+33612345678" || s.User.ID == first.User.ID {
		t.Fatalf("international: %+v", s.User)
	}
	// A malformed number: refused before anything is stored or sent.
	before := e.count(t, `SELECT count(*) FROM auth_otp_challenges`)
	for _, bad := range []string{"0812", "abcdefghij", "+243 12 34", ""} {
		if _, _, err := svc.RequestOTP(ctx, bad); !errors.Is(err, domain.ErrInvalidPhone) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM auth_otp_challenges`); n != before {
		t.Fatal("a malformed number stored a challenge")
	}

	// Wrong code, then the right one, then the right one again (used up).
	id, _, err := svc.RequestOTP(ctx, "0810000301")
	if err != nil {
		t.Fatal(err)
	}
	code := e.meta.last(t).Code
	var hash string
	if err := e.db.DB.QueryRowContext(ctx, `SELECT code_hash FROM auth_otp_challenges WHERE id = $1`, id).Scan(&hash); err != nil || strings.Contains(hash, code) || len(hash) != 64 {
		t.Fatalf("only a keyed hash is stored: %q %v", hash, err)
	}
	if _, err := svc.VerifyOTP(ctx, id, wrongCode(code)); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Fatalf("wrong code: %v", err)
	}
	if _, err := svc.VerifyOTP(ctx, id, code); err != nil {
		t.Fatalf("right code: %v", err)
	}
	if _, err := svc.VerifyOTP(ctx, id, code); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Fatalf("a used code: %v", err)
	}

	// The same code sent many times at once opens one session.
	id, _, _ = svc.RequestOTP(ctx, "0810000301")
	code = e.meta.last(t).Code
	var opened int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.VerifyOTP(ctx, id, code); err == nil {
				atomic.AddInt32(&opened, 1)
			}
		}()
	}
	wg.Wait()
	if opened != 1 {
		t.Fatalf("concurrent use of one code opened %d sessions", opened)
	}

	// Too many attempts: after five wrong ones the right code is refused too.
	id, _, _ = svc.RequestOTP(ctx, "0810000301")
	code = e.meta.last(t).Code
	for i := 0; i < identity.DefaultMaxAttempts; i++ {
		if _, err := svc.VerifyOTP(ctx, id, wrongCode(code)); !errors.Is(err, domain.ErrInvalidOTP) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, err := svc.VerifyOTP(ctx, id, code); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Fatalf("after too many attempts: %v", err)
	}

	// Expired.
	id, _, _ = svc.RequestOTP(ctx, "0810000301")
	code = e.meta.last(t).Code
	atomic.AddInt64(e.now, int64(identity.DefaultCodeTTL/time.Second)+1)
	if _, err := svc.VerifyOTP(ctx, id, code); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Fatalf("expired code: %v", err)
	}
	// A restart between the request and the verification loses nothing.
	id, _, _ = svc.RequestOTP(ctx, "0810000301")
	code = e.meta.last(t).Code
	restarted := e.identity(t)
	if s, err := restarted.VerifyOTP(ctx, id, code); err != nil || s.User.ID != first.User.ID {
		t.Fatalf("after a restart: %v", err)
	}
	if _, err := e.identity(t).VerifyOTP(ctx, id, code); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Fatalf("replay after a restart: %v", err)
	}

	// WhatsApp refuses the message: no session, no usable code, the provider's code is kept; then a retry works.
	e.meta.mode.Store("refuse")
	if _, _, err := svc.RequestOTP(ctx, "0810000302"); err == nil || errors.Is(err, domain.ErrInvalidPhone) {
		t.Fatalf("a refused message must be an error: %v", err)
	}
	failed := e.count(t, `SELECT count(*) FROM auth_otp_challenges WHERE phone = '+243810000302' AND delivery_status = 'failed' AND delivery_error = '132001' AND consumed_at IS NOT NULL`)
	if failed != 1 {
		t.Fatalf("a refused message: %d recorded", failed)
	}
	// WhatsApp does not answer in time.
	e.meta.mode.Store("slow")
	if _, _, err := svc.RequestOTP(ctx, "0810000302"); err == nil {
		t.Fatal("a timeout must be an error")
	}
	if n := e.count(t, `SELECT count(*) FROM auth_otp_challenges WHERE phone = '+243810000302' AND delivery_error = 'timeout' AND consumed_at IS NOT NULL`); n != 1 {
		t.Fatalf("timeout recorded: %d", n)
	}
	time.Sleep(slowAnswer - sendTimeout + 200*time.Millisecond) // let the slow answer finish
	e.meta.mode.Store("ok")
	if s := e.signInByPhone(t, svc, "0810000302"); s.User.Phone != "+243810000302" {
		t.Fatalf("retry: %+v", s.User)
	}
}

// Accepted is not delivered: the status only changes when WhatsApp's signed webhook says so, and never goes back.
func TestOTPDeliveryStatus_FromTheSignedWebhook(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	svc := e.identity(t)
	repo := postgres.NewOTPChallengeRepository(e.db.DB)
	const secret = "webhook-test-secret"
	adapter := whatsapp.NewAdapter(whatsapp.Config{WebhookSecret: secret})
	webhook := api.WithDeliveryStatuses(adapter, identity.NewDeliveryTracker(repo, zerolog.Nop()),
		api.NewWhatsAppHandler(statusOnlyWebhook{adapter}, adapter).WebhookH)
	post := func(messageID, status string, code int, signature string) int {
		errs := ""
		if code != 0 {
			errs = fmt.Sprintf(`,"errors":[{"code":%d,"title":"x"}]`, code)
		}
		body := []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"WABA","changes":[{"value":{"statuses":[{"id":%q,"status":%q%s}]}}]}]}`, messageID, status, errs))
		if signature == "" {
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(body)
			signature = "sha256=" + hex.EncodeToString(mac.Sum(nil))
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/whatsapp", bytes.NewReader(body))
		req.Header.Set("X-Hub-Signature-256", signature)
		rec := httptest.NewRecorder()
		webhook(rec, req)
		return rec.Code
	}
	status := func(id string) domain.OTPDelivery {
		d, err := svc.OTPDelivery(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}

	id, _, err := svc.RequestOTP(ctx, "0810000310")
	if err != nil {
		t.Fatal(err)
	}
	wamid := e.meta.last(t).ID
	if got := status(id); got.Status != domain.DeliveryAccepted {
		t.Fatalf("after the send: %+v", got)
	}
	if code := post(wamid, "failed", 131026, "sha256=00"); code != http.StatusUnauthorized || status(id).Status != domain.DeliveryAccepted {
		t.Fatalf("an unsigned status must change nothing: %d %+v", code, status(id))
	}
	if code := post(wamid, "failed", 131026, ""); code != http.StatusOK {
		t.Fatalf("webhook: %d", code)
	}
	if got := status(id); got.Status != domain.DeliveryFailed || got.ErrorCode != "131026" {
		t.Fatalf("failed: %+v", got)
	}

	id, _, _ = svc.RequestOTP(ctx, "0810000310")
	wamid = e.meta.last(t).ID
	post(wamid, "delivered", 0, "")
	post(wamid, "sent", 0, "") // late
	if got := status(id); got.Status != domain.DeliveryDelivered {
		t.Fatalf("a late 'sent' must not undo 'delivered': %+v", got)
	}
	if got := status("not-a-challenge"); got.Status != domain.DeliveryUnknown {
		t.Fatalf("unknown id: %+v", got)
	}
}

// statusOnlyWebhook verifies signatures like the bridge; these payloads hold no message to process.
type statusOnlyWebhook struct{ adapter *whatsapp.Adapter }

func (s statusOnlyWebhook) VerifyWebhook(body []byte, signature string) error {
	return s.adapter.VerifyWebhookSignature(body, signature)
}
func (s statusOnlyWebhook) ProcessWebhook(context.Context, domain.Channel, string, string, string, []domain.Message) (*domain.ConversationResponse, error) {
	return nil, errors.New("no message expected")
}

func TestPhoneLinkAndNonceReplay_OnTheRealSchema(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	svc := e.identity(t)
	google := func(subject string) (*identity.Session, string, string) {
		nonce, _, err := svc.GoogleNonce()
		if err != nil {
			t.Fatal(err)
		}
		credential := e.google.Sign(t, googletest.Token{Subject: subject, Audience: googleClientID, Nonce: nonce, Name: "G " + subject})
		s, err := svc.SignInWithGoogle(ctx, credential, nonce)
		if err != nil {
			t.Fatal(err)
		}
		return s, credential, nonce
	}
	g, credential, nonce := google("google-link-1")

	// The same credential presented again (stolen, replayed) is refused, also after a restart.
	if _, err := e.identity(t).SignInWithGoogle(ctx, credential, nonce); !errors.Is(err, identity.ErrGoogleToken) {
		t.Fatalf("replayed Google credential: %v", err)
	}

	phoneOwner := e.signInByPhone(t, svc, "0810000320")

	// A number another account uses is only refused to someone who proves they hold it, and nothing moves.
	id, _, err := svc.RequestPhoneLink(ctx, g.User.ID, "0810000320")
	if err != nil {
		t.Fatalf("asking says nothing about who has the number: %v", err)
	}
	if _, err := svc.VerifyPhoneLink(ctx, g.User.ID, id, e.meta.last(t).Code); !errors.Is(err, identity.ErrPhoneTaken) {
		t.Fatalf("taken number: %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM users WHERE phone = '+243810000320' AND id = $1`, phoneOwner.User.ID); n != 1 {
		t.Fatal("the number moved")
	}

	// A sign-in code cannot link, and a linking code cannot sign in.
	signInID, _, _ := svc.RequestOTP(ctx, "0810000321")
	if _, err := svc.VerifyPhoneLink(ctx, g.User.ID, signInID, e.meta.last(t).Code); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Fatalf("a sign-in code used to link: %v", err)
	}
	linkID, _, _ := svc.RequestPhoneLink(ctx, g.User.ID, "0810000321")
	linkCode := e.meta.last(t).Code
	if _, err := svc.VerifyOTP(ctx, linkID, linkCode); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Fatalf("a linking code used to sign in: %v", err)
	}
	// Another account cannot use a code issued for this one.
	other, _, _ := google("google-link-2")
	if _, err := svc.VerifyPhoneLink(ctx, other.User.ID, linkID, linkCode); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Fatalf("someone else's linking code: %v", err)
	}
	user, err := svc.VerifyPhoneLink(ctx, g.User.ID, linkID, linkCode)
	if err != nil || user.Phone != "+243810000321" {
		t.Fatalf("link: %v %+v", err, user)
	}
	// The number and Google now open the same account; WhatsApp resolves the sender to it too.
	if s := e.signInByPhone(t, svc, "+243810000321"); s.User.ID != g.User.ID {
		t.Fatal("the linked number opened another account")
	}
	sender, err := identity.FindOrCreateVerifiedUser(ctx, postgres.NewUserRepository(e.db.DB), "+243810000321", time.Now().Unix())
	if err != nil || sender.ID != g.User.ID {
		t.Fatalf("WhatsApp sender: %v", err)
	}
	if _, _, err := svc.RequestPhoneLink(ctx, g.User.ID, "0810000322"); !errors.Is(err, identity.ErrPhoneAlreadySet) {
		t.Fatalf("changing a number is not offered: %v", err)
	}
	// Staff accounts are not given a number from here.
	if _, err := e.db.DB.ExecContext(ctx, `INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'admin'`, other.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.RequestPhoneLink(ctx, other.User.ID, "0810000323"); !errors.Is(err, identity.ErrStaffPhone) {
		t.Fatalf("staff: %v", err)
	}
}

// countingHandler plays a commerce use case and counts how often the runtime really ran it.
type countingHandler struct {
	action domain.CommerceActionType
	ran    *int32
	data   interface{}
}

func (h countingHandler) ActionType() domain.CommerceActionType { return h.action }
func (h countingHandler) Handle(context.Context, domain.CommerceActor, map[string]interface{}) (interface{}, error) {
	if h.ran != nil {
		atomic.AddInt32(h.ran, 1)
	}
	return h.data, nil
}

type chatAPI struct {
	t      *testing.T
	server http.Handler
}

func (c chatAPI) do(method, path, token string, body interface{}) (int, map[string]interface{}) {
	c.t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	c.server.ServeHTTP(rec, req)
	out := map[string]interface{}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (c chatAPI) say(token, sender, text string) (int, map[string]interface{}) {
	return c.do(http.MethodPost, "/api/v1/conversations/message", token,
		map[string]string{"channel": "web", "sender_external_id": sender, "message_text": text, "message_idempotency_key": domain.NewID(), "locale": "fr"})
}

func object(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}

// replyOf returns the text, the metadata and the confirmation token of an answer.
func replyOf(body map[string]interface{}) (string, map[string]interface{}, string) {
	resp := object(body["response"])
	if resp == nil {
		resp = object(body["Response"])
	}
	pick := func(m map[string]interface{}, a, b string) interface{} {
		if v, ok := m[a]; ok {
			return v
		}
		return m[b]
	}
	text, _ := pick(resp, "text", "Text").(string)
	confirmation := object(pick(resp, "confirmation", "Confirmation"))
	token, _ := object(pick(confirmation, "details", "Details"))["confirmation_token"].(string)
	return text, object(pick(resp, "metadata", "Metadata")), token
}

func TestConversationContinuity_AcrossSignIn(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	svc := e.identity(t)

	var orders int32
	listing := "123e4567-e89b-12d3-a456-426614174999"
	registry := commerce.NewHandlerRegistry()
	registry.Register(countingHandler{action: domain.ActionSearchListings, data: map[string]interface{}{"items": []domain.SearchResult{
		{ListingID: listing, Title: "Panneau solaire 550 W", PriceAmount: 120, PriceCurrency: "USD"}}}})
	registry.Register(countingHandler{action: domain.ActionCreateOrder, ran: &orders, data: map[string]interface{}{"order_id": "ord-1", "id": "ord-1"}})
	runtime := commerce.NewCommerceActionRuntime(commerce.RuntimeConfig{Logger: zerolog.Nop(), HandlerRegistry: registry,
		IdempotencyStore: commerce.NewInMemoryIdempotencyStore(), ConfirmationPolicy: commerce.NewDefaultConfirmationPolicy(),
		ParameterValidator: commerce.NewDefaultParameterValidator()})
	// Building it again is a restart of conversation-service.
	service := func() chatAPI {
		store := postgres.NewConversationStore(e.db.DB)
		processor := conversation.NewConversationProcessor(conversation.ProcessorConfig{Logger: zerolog.Nop(), ConversationStore: store,
			ContextStore: postgres.NewConversationContextStore(e.db.DB), MessageStore: postgres.NewMessageStore(e.db.DB), Runtime: runtime})
		h := api.NewConversationHandler(conversation.NewProcessorService(processor), zerolog.Nop()).
			WithHistory(conversation.NewHistoryService(store, store, postgres.NewMessageStore(e.db.DB)).WithWriter(store))
		return chatAPI{t, auth.NewAuthenticator(e.tokens).Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			api.HandleConversationRoutes(h, w, r)
		}))}
	}
	chat := service()
	sender := "web-" + domain.NewID()

	// A visitor explains the need, picks an offer and asks to order it.
	code, body := chat.say("", sender, "Je cherche 20 panneaux solaires de 550 W à Kinshasa")
	if code != http.StatusOK {
		t.Fatalf("search: %d %v", code, body)
	}
	convID, _ := body["conversation_id"].(string)
	code, body = chat.say("", sender, "Je commande le numéro 1")
	text, meta, token := replyOf(body)
	if code != http.StatusOK || meta["requires_authentication"] != true || token != "" || body["conversation_id"] != convID {
		t.Fatalf("a visitor is asked to sign in: %d %q %v", code, text, meta)
	}
	if orders != 0 {
		t.Fatal("a visitor's order ran")
	}
	claimBody := map[string]string{"sender_external_id": sender, "conversation_id": convID, "locale": "fr"}
	claim := func(token string, b interface{}) (int, map[string]interface{}) {
		return chat.do(http.MethodPost, "/api/v1/conversations/claim", token, b)
	}
	if code, _ := claim("", claimBody); code != http.StatusUnauthorized {
		t.Fatalf("claim without a session: %d", code)
	}

	// Sign-in by phone, then conversation-service restarts before the claim.
	me := e.signInByPhone(t, svc, "0810000330")
	stranger := e.signInByPhone(t, svc, "0810000331")
	chat = service()

	// Knowing the conversation id attaches nothing.
	for _, forged := range []map[string]string{
		{"sender_external_id": convID},
		{"sender_external_id": "web-" + domain.NewID(), "conversation_id": convID},
		{"sender_external_id": "short"},
		{"sender_external_id": sender, "conversation_id": domain.NewID()},
	} {
		if code, _ := claim(stranger.AccessToken, forged); code != http.StatusNotFound {
			t.Fatalf("forged claim %v: %d", forged, code)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM conversations WHERE id = $1 AND customer_id IS NULL`, convID); n != 1 {
		t.Fatal("a forged claim attached the conversation")
	}

	code, body = claim(me.AccessToken, claimBody)
	if code != http.StatusOK || body["status"] != "claimed" || body["conversation_id"] != convID {
		t.Fatalf("claim: %d %v", code, body)
	}
	resumed := object(body["reply"])
	text, _, token = replyOf(resumed)
	if resumed == nil || !strings.Contains(text, "Je reprends là où nous en étions") || orders != 0 {
		t.Fatalf("the interrupted request is put back, not run: %q %v orders=%d", text, resumed, orders)
	}
	// The quantity was never given: it is asked, then the order is put up for approval.
	if token == "" {
		code, body = chat.say(me.AccessToken, sender, "20")
		text, _, token = replyOf(body)
		if code != http.StatusOK || token == "" {
			t.Fatalf("after the quantity: %d %q %v", code, text, body)
		}
	}
	if orders != 0 {
		t.Fatal("nothing may be ordered before the approval")
	}

	// Asking again attaches nothing twice and writes nothing twice.
	messagesBefore := e.count(t, `SELECT count(*) FROM messages WHERE conversation_id = $1`, convID)
	code, body = claim(me.AccessToken, claimBody)
	if code != http.StatusOK || body["status"] != "already_owned" {
		t.Fatalf("second claim: %d %v", code, body)
	}
	if n := e.count(t, `SELECT count(*) FROM messages WHERE conversation_id = $1`, convID); n != messagesBefore {
		t.Fatalf("a repeated claim added messages: %d -> %d", messagesBefore, n)
	}

	// Someone else: no claim, no message, no transcript, no confirmation, even with every identifier.
	if code, _ := claim(stranger.AccessToken, claimBody); code != http.StatusForbidden {
		t.Fatalf("claimed by another account: %d", code)
	}
	if code, _ := chat.say(stranger.AccessToken, sender, "oui"); code != http.StatusForbidden {
		t.Fatalf("another account writes in it: %d", code)
	}
	if code, _ := chat.say("", sender, "oui"); code != http.StatusForbidden {
		t.Fatalf("a signed-out visitor writes in an owned conversation: %d", code)
	}
	if code, _ := chat.do(http.MethodGet, "/api/v1/conversations/"+convID+"/messages", stranger.AccessToken, nil); code != http.StatusForbidden {
		t.Fatalf("another account reads it: %d", code)
	}
	if code, _ := chat.do(http.MethodPost, "/api/v1/conversations/"+convID+"/confirm", stranger.AccessToken, map[string]string{"token": token}); code != http.StatusForbidden {
		t.Fatalf("another account confirms: %d", code)
	}

	// The owner finds the whole conversation, once.
	code, body = chat.do(http.MethodGet, "/api/v1/conversations/"+convID+"/messages", me.AccessToken, nil)
	items, _ := body["items"].([]interface{})
	seen := map[string]int{}
	for _, v := range items {
		seen[fmt.Sprint(object(v)["text"])]++
	}
	if code != http.StatusOK || seen["Je cherche 20 panneaux solaires de 550 W à Kinshasa"] != 1 || seen["Je commande le numéro 1"] != 1 {
		t.Fatalf("transcript: %d %v", code, seen)
	}
	code, body = chat.do(http.MethodGet, "/api/v1/conversations?channel=web", me.AccessToken, nil)
	if list, _ := body["items"].([]interface{}); code != http.StatusOK || len(list) != 1 {
		t.Fatalf("one conversation in the account: %d %v", code, body)
	}

	// The explicit approval orders once; approving again does nothing.
	if code, body = chat.do(http.MethodPost, "/api/v1/conversations/"+convID+"/confirm", me.AccessToken, map[string]string{"token": token}); code != http.StatusOK {
		t.Fatalf("confirm: %d %v", code, body)
	}
	if code, _ = chat.do(http.MethodPost, "/api/v1/conversations/"+convID+"/confirm", me.AccessToken, map[string]string{"token": token}); code != http.StatusBadRequest {
		t.Fatalf("confirm twice: %d", code)
	}
	claim(me.AccessToken, claimBody)
	chat.say(me.AccessToken, sender, "oui")
	if orders != 1 {
		t.Fatalf("orders: %d", orders)
	}

	// Two accounts claiming one conversation at the same instant: exactly one gets it.
	raced := "web-" + domain.NewID()
	if code, _ := chat.say("", raced, "Je cherche un groupe électrogène"); code != http.StatusOK {
		t.Fatal("guest message")
	}
	var wins, refusals int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		who := me.AccessToken
		if i%2 == 1 {
			who = stranger.AccessToken
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch code, body := claim(who, map[string]string{"sender_external_id": raced}); {
			case code == http.StatusOK && body["status"] == "claimed":
				atomic.AddInt32(&wins, 1)
			case code == http.StatusForbidden:
				atomic.AddInt32(&refusals, 1)
			}
		}()
	}
	wg.Wait()
	if wins != 1 || refusals != 6 {
		t.Fatalf("race: %d claimed, %d refused", wins, refusals)
	}

	// The web API cannot open a WhatsApp conversation (its identity there is a phone number).
	code, _ = chat.do(http.MethodPost, "/api/v1/conversations/message", "", map[string]string{"channel": "whatsapp", "sender_external_id": "WABA:+243810000330", "message_text": "bonjour"})
	if code != http.StatusBadRequest || e.count(t, `SELECT count(*) FROM conversations WHERE channel = 'whatsapp'`) != 0 {
		t.Fatalf("whatsapp channel over the web API: %d", code)
	}
	_ = ctx
}

// Migration 000040 rolls back and applies again.
func TestMigration000040_DownAndUp(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	raw, err := os.ReadFile(migrationsDir + "/000040_auth_continuity.sql")
	if err != nil {
		t.Fatal(err)
	}
	down := string(raw)[strings.Index(string(raw), "-- +goose Down"):]
	for name, sql := range map[string]string{"down": down} {
		if _, err := e.db.DB.ExecContext(ctx, sql); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'auth_otp_challenges' AND column_name = 'purpose'`); n != 0 {
		t.Fatal("down left the column")
	}
	if _, err := e.db.DB.ExecContext(ctx, extractUpSection(string(raw))); err != nil {
		t.Fatalf("up again: %v", err)
	}
	e.signInByPhone(t, e.identity(t), "0810000340")
}
