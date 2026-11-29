package whatsapp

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
// configured, and follow replies only when it is not.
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
	if meta.Configured() {
		templates = meta
	}
	return replies, templates
}
