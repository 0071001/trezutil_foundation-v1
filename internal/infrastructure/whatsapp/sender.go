package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"strings"
	"time"
)

// SenderConfig configures the WhatsApp Cloud API sender.
type SenderConfig struct {
	// BaseURL is the Graph API base, e.g. https://graph.facebook.com/v20.0
	// (or Kapso's proxy of it, KapsoBaseURL).
	BaseURL       string
	PhoneNumberID string
	// AccessToken is a Meta token, sent as "Authorization: Bearer".
	AccessToken string
	// APIKey is a Kapso API key, sent as "X-API-Key"; Kapso's proxy refuses it
	// as a bearer token. When set, it is used instead of AccessToken.
	APIKey string
	// OTPTemplate is the name of an approved "authentication" template used to
	// deliver sign-in codes outside the 24h customer-service window. When empty,
	// codes are sent as plain text (only deliverable inside that window).
	OTPTemplate     string
	OTPTemplateLang string
	Timeout         time.Duration
	HTTPClient      *http.Client
	// PublicMediaOnly makes FetchMedia refuse an address that is not https or that points inside a private network
	// (loopback, private ranges, link-local, the cloud metadata address). Turned on in production; the provider's
	// media addresses are public. Left off where an emulator on a private address stands in for the provider.
	PublicMediaOnly bool
}

// Configured reports whether the sender has everything needed to call the API.
func (c SenderConfig) Configured() bool {
	return c.BaseURL != "" && c.PhoneNumberID != "" && (c.AccessToken != "" || c.APIKey != "")
}

// Sender delivers outbound WhatsApp messages via the Cloud API.
type Sender struct {
	cfg    SenderConfig
	client *http.Client
}

// ErrSenderNotConfigured is returned when outbound credentials are missing.
var ErrSenderNotConfigured = errors.New("whatsapp sender not configured")

// NewSender creates a Cloud API sender.
// maxMediaBytes bounds what is downloaded for one photo.
const maxMediaBytes = 8 << 20

func (s *Sender) authorize(req *http.Request) {
	if s.cfg.APIKey != "" {
		req.Header.Set("X-API-Key", s.cfg.APIKey)
	} else {
		req.Header.Set("Authorization", "Bearer "+s.cfg.AccessToken)
	}
}

// FetchMedia downloads a picture a person sent. The message carries an address (url) or, with Meta, an id that is
// first turned into an address. The credentials are only sent to the provider's own addresses.
func (s *Sender) FetchMedia(ctx context.Context, id, url string) ([]byte, error) {
	get := func(u string, json bool) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		s.authorize(req)
		return s.client.Do(req)
	}
	if url == "" && id != "" {
		resp, err := get(fmt.Sprintf("%s/%s", s.cfg.BaseURL, id), true)
		if err != nil {
			return nil, fmt.Errorf("whatsapp media lookup failed: %w", err)
		}
		var meta struct {
			URL string `json:"url"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&meta)
		resp.Body.Close()
		if err != nil || meta.URL == "" {
			return nil, fmt.Errorf("whatsapp media lookup returned no address (%d)", resp.StatusCode)
		}
		url = meta.URL
	}
	if url == "" {
		return nil, errors.New("whatsapp media has no address")
	}
	if s.cfg.PublicMediaOnly {
		if err := checkPublicMediaURL(ctx, url); err != nil {
			return nil, err
		}
	}
	resp, err := get(url, false)
	if err != nil {
		return nil, fmt.Errorf("whatsapp media download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("whatsapp media download refused (%d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxMediaBytes {
		return nil, errors.New("whatsapp media too large")
	}
	return data, nil
}

func NewSender(cfg SenderConfig) *Sender {
	client := cfg.HTTPClient
	if client == nil {
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = 10 * time.Second
		}
		client = &http.Client{Timeout: timeout}
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.OTPTemplateLang == "" {
		cfg.OTPTemplateLang = "en"
	}
	return &Sender{cfg: cfg, client: client}
}

// SendText sends a plain text message to a WhatsApp user (E.164 or wa_id), in
// several parts when it is longer than WhatsApp accepts.
func (s *Sender) SendText(ctx context.Context, to, text string) error {
	for _, part := range splitText(text, maxTextLength) {
		if err := s.post(ctx, map[string]interface{}{
			"messaging_product": "whatsapp",
			"recipient_type":    "individual",
			"to":                strings.TrimPrefix(to, "+"),
			"type":              "text",
			"text":              map[string]interface{}{"body": part, "preview_url": false},
		}); err != nil {
			return err
		}
	}
	return nil
}

// maxTextLength is the most characters WhatsApp accepts in one text message.
const maxTextLength = 4096

// splitText cuts text into parts of at most limit characters, at a line break or
// a space when one falls in the second half of a part.
func splitText(text string, limit int) []string {
	runes := []rune(text)
	var parts []string
	for len(runes) > limit {
		cut := lastBreak(runes[:limit], '\n')
		if cut == 0 {
			cut = lastBreak(runes[:limit], ' ')
		}
		if cut == 0 {
			cut = limit
		}
		parts = append(parts, string(runes[:cut]))
		runes = runes[cut:]
	}
	return append(parts, string(runes))
}

// lastBreak is the length up to and including the last sep in the second half of
// runes, or 0 when there is none.
func lastBreak(runes []rune, sep rune) int {
	for i := len(runes); i > len(runes)/2; i-- {
		if runes[i-1] == sep {
			return i
		}
	}
	return 0
}

// SendOutbound delivers messages in order. A photo WhatsApp refuses is skipped,
// and refused buttons or lists are written out as text, so the reply always
// arrives; the error reports what was refused. Other rich messages are flattened
// to text.
func (s *Sender) SendOutbound(ctx context.Context, to string, messages []OutboundMessage) error {
	var refused []error
	for _, m := range messages {
		switch m.Type {
		case OutboundImage:
			if err := s.sendImage(ctx, to, m); err != nil {
				refused = append(refused, fmt.Errorf("photo: %w", err))
			}
			continue
		case OutboundReplyButtons, OutboundList:
			if err := s.sendInteractive(ctx, to, m); err != nil {
				refused = append(refused, fmt.Errorf("%s: %w", m.Type, err))
				if err := s.SendText(ctx, to, plainText(m)); err != nil {
					return errors.Join(append(refused, err)...)
				}
			}
			continue
		}
		text := m.Text
		if text == "" {
			parts := []string{}
			if m.Body != "" {
				parts = append(parts, m.Body)
			}
			for _, b := range m.Buttons {
				if b.Title != "" {
					parts = append(parts, "• "+b.Title)
				}
			}
			if m.Footer != "" {
				parts = append(parts, m.Footer)
			}
			text = strings.Join(parts, "\n")
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		if err := s.SendText(ctx, to, text); err != nil {
			return errors.Join(append(refused, err)...)
		}
	}
	return errors.Join(refused...)
}

// Send implements domain.OTPProvider by delivering a sign-in code.
func (s *Sender) Send(ctx context.Context, destination string, code string) error {
	_, err := s.SendWithReceipt(ctx, destination, code)
	return err
}

// SendWithReceipt implements domain.OTPReceiptProvider: it returns the id WhatsApp gave the message ("" when the
// answer names none: its delivery cannot be followed). An id only says WhatsApp accepted it, not that it arrived.
func (s *Sender) SendWithReceipt(ctx context.Context, destination string, code string) (string, error) {
	return s.postID(ctx, s.codeMessage(destination, code))
}

// codeMessage is the message carrying a sign-in code: the authentication template when one is named (its code is
// both the body parameter and the copy-code button's), plain text otherwise (delivered only within 24 hours of the
// person's last message).
func (s *Sender) codeMessage(destination, code string) map[string]interface{} {
	if s.cfg.OTPTemplate == "" {
		return map[string]interface{}{
			"messaging_product": "whatsapp",
			"recipient_type":    "individual",
			"to":                strings.TrimPrefix(destination, "+"),
			"type":              "text",
			"text": map[string]interface{}{"preview_url": false,
				"body": fmt.Sprintf("Your Trezutil verification code is %s. It expires in 5 minutes. Never share it.", code)},
		}
	}
	return map[string]interface{}{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                strings.TrimPrefix(destination, "+"),
		"type":              "template",
		"template": map[string]interface{}{
			"name":     s.cfg.OTPTemplate,
			"language": map[string]string{"code": s.cfg.OTPTemplateLang},
			"components": []interface{}{
				map[string]interface{}{
					"type":       "body",
					"parameters": []interface{}{map[string]string{"type": "text", "text": code}},
				},
				map[string]interface{}{
					"type":       "button",
					"sub_type":   "url",
					"index":      "0",
					"parameters": []interface{}{map[string]string{"type": "text", "text": code}},
				},
			},
		},
	}
}

func (s *Sender) post(ctx context.Context, payload map[string]interface{}) error {
	_, err := s.postID(ctx, payload)
	return err
}

// postID sends a message and returns the id WhatsApp gave it ("wamid…").
func (s *Sender) postID(ctx context.Context, payload map[string]interface{}) (string, error) {
	if !s.cfg.Configured() {
		return "", ErrSenderNotConfigured
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	url := fmt.Sprintf("%s/%s/messages", s.cfg.BaseURL, s.cfg.PhoneNumberID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	if s.cfg.APIKey != "" {
		req.Header.Set("X-API-Key", s.cfg.APIKey)
	} else {
		req.Header.Set("Authorization", "Bearer "+s.cfg.AccessToken)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("whatsapp send failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		// Never echo the credentials; the provider body carries only an error code/message.
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", newProviderError(resp.StatusCode, detail)
	}
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&out)
	_, _ = io.Copy(io.Discard, resp.Body)
	if len(out.Messages) > 0 {
		return out.Messages[0].ID, nil
	}
	return "", nil
}

// SendTemplate sends an approved template with its body parameters (outside the 24 h window, Meta delivers only
// templates). It returns WhatsApp's message id.
func (s *Sender) SendTemplate(ctx context.Context, to, name, language string, params []string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("no template name")
	}
	if language == "" {
		language = "fr"
	}
	parameters := make([]interface{}, 0, len(params))
	for _, p := range params {
		// A template parameter cannot hold new lines, tabs or more than four spaces in a row.
		p = strings.Join(strings.Fields(p), " ")
		parameters = append(parameters, map[string]string{"type": "text", "text": p})
	}
	template := map[string]interface{}{"name": name, "language": map[string]string{"code": language}}
	if len(parameters) > 0 {
		template["components"] = []interface{}{map[string]interface{}{"type": "body", "parameters": parameters}}
	}
	return s.postID(ctx, map[string]interface{}{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                strings.TrimPrefix(to, "+"),
		"type":              "template",
		"template":          template,
	})
}

// checkPublicMediaURL refuses a media address that could reach our own network, where the sender's credentials and
// the response would be of use to an attacker (server-side request forgery). The address comes from the provider's
// signed payload, so this is a second line, not the first.
func checkPublicMediaURL(ctx context.Context, raw string) error {
	u, err := neturl.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return errors.New("whatsapp media address must be https")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(ips) == 0 {
		return errors.New("whatsapp media host does not resolve")
	}
	for _, ip := range ips {
		if isInternalIP(ip.IP) {
			return errors.New("whatsapp media address points inside a private network")
		}
	}
	return nil
}

func isInternalIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4(169, 254, 169, 254))
}
