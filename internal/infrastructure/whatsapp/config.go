package whatsapp

import "strings"

const (
	metaBaseURL = "https://graph.facebook.com/v20.0"
	// KapsoBaseURL is Kapso's proxy of Meta's Cloud API.
	KapsoBaseURL = "https://api.kapso.ai/meta/whatsapp/v24.0"
)

// ConversationSenderConfigs returns how the conversation service sends, read
// with getenv (key, default).
//
// replies answer incoming messages: through Kapso as soon as KAPSO_API_KEY is
// set, otherwise through Meta (WHATSAPP_*). An incomplete Kapso setup does not
// fall back to Meta, which would answer from another number.
//
// templates are the messages sent first (supplier negotiation). An approved
// template belongs to one account, so they stay on Meta whenever it is
// configured, and follow replies only when it is not, or when
// NEGOTIATION_WHATSAPP_PROVIDER=kapso says the template is on the Kapso account.
func ConversationSenderConfigs(getenv func(key, def string) string) (replies, templates SenderConfig) {
	meta := SenderConfig{
		BaseURL:       getenv("WHATSAPP_API_BASE_URL", metaBaseURL),
		PhoneNumberID: getenv("WHATSAPP_PHONE_NUMBER_ID", ""),
		AccessToken:   getenv("WHATSAPP_ACCESS_TOKEN", ""),
	}
	replies = meta
	if apiKey := getenv("KAPSO_API_KEY", ""); apiKey != "" {
		replies = SenderConfig{
			BaseURL:       getenv("KAPSO_API_BASE_URL", KapsoBaseURL),
			PhoneNumberID: getenv("KAPSO_PHONE_NUMBER_ID", ""),
			APIKey:        apiKey,
		}
	}
	templates = replies
	// In production a media address must be public https: see SenderConfig.PublicMediaOnly.
	production := strings.EqualFold(strings.TrimSpace(getenv("APP_ENV", "")), "production")
	replies.PublicMediaOnly, templates.PublicMediaOnly = production, production
	onKapso := strings.EqualFold(strings.TrimSpace(getenv("NEGOTIATION_WHATSAPP_PROVIDER", "")), "kapso")
	if meta.Configured() && !onKapso {
		templates = meta
	}
	return replies, templates
}

// OTPSenderConfig returns how sign-in codes are sent. With OTP_WHATSAPP_PROVIDER=kapso they leave from the number
// connected to Kapso (KAPSO_*), whose account must hold the approved authentication template; otherwise from the Meta
// access (WHATSAPP_*). The choice is explicit: setting up conversations never moves the codes to another number, and an
// incomplete Kapso setup does not fall back to Meta.
func OTPSenderConfig(getenv func(key, def string) string) SenderConfig {
	cfg := SenderConfig{
		BaseURL:         getenv("WHATSAPP_API_BASE_URL", metaBaseURL),
		PhoneNumberID:   getenv("WHATSAPP_PHONE_NUMBER_ID", ""),
		AccessToken:     getenv("WHATSAPP_ACCESS_TOKEN", ""),
		OTPTemplate:     getenv("WHATSAPP_OTP_TEMPLATE", ""),
		OTPTemplateLang: getenv("WHATSAPP_OTP_TEMPLATE_LANG", "en"),
	}
	if strings.EqualFold(strings.TrimSpace(getenv("OTP_WHATSAPP_PROVIDER", "")), "kapso") {
		cfg.BaseURL = getenv("KAPSO_API_BASE_URL", KapsoBaseURL)
		cfg.PhoneNumberID = getenv("KAPSO_PHONE_NUMBER_ID", "")
		cfg.APIKey, cfg.AccessToken = getenv("KAPSO_API_KEY", ""), ""
	}
	return cfg
}
