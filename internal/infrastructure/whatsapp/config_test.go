package whatsapp

import "testing"

func TestConversationSenderConfigs(t *testing.T) {
	meta := map[string]string{"WHATSAPP_PHONE_NUMBER_ID": "meta-number", "WHATSAPP_ACCESS_TOKEN": "meta-token"}
	kapso := map[string]string{"KAPSO_API_KEY": "kapso-key", "KAPSO_PHONE_NUMBER_ID": "kapso-number"}
	metaCfg := SenderConfig{BaseURL: metaBaseURL, PhoneNumberID: "meta-number", AccessToken: "meta-token"}
	kapsoCfg := SenderConfig{BaseURL: KapsoBaseURL, PhoneNumberID: "kapso-number", APIKey: "kapso-key"}
	unset := SenderConfig{BaseURL: metaBaseURL}

	cases := []struct {
		name               string
		env                []map[string]string
		replies, templates SenderConfig
	}{
		{"nothing set", nil, unset, unset},
		{"meta only", []map[string]string{meta}, metaCfg, metaCfg},
		{"kapso only", []map[string]string{kapso}, kapsoCfg, kapsoCfg},
		{"both: replies on kapso, templates on meta", []map[string]string{meta, kapso}, kapsoCfg, metaCfg},
		{"kapso without a number does not fall back to meta for replies",
			[]map[string]string{meta, {"KAPSO_API_KEY": "kapso-key"}},
			SenderConfig{BaseURL: KapsoBaseURL, APIKey: "kapso-key"}, metaCfg},
		{"templates held by the kapso account",
			[]map[string]string{meta, kapso, {"NEGOTIATION_WHATSAPP_PROVIDER": "kapso"}}, kapsoCfg, kapsoCfg},
		{"a kapso number without a key changes nothing",
			[]map[string]string{meta, {"KAPSO_PHONE_NUMBER_ID": "kapso-number"}}, metaCfg, metaCfg},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := map[string]string{}
			for _, values := range c.env {
				for k, v := range values {
					env[k] = v
				}
			}
			replies, templates := ConversationSenderConfigs(func(key, def string) string {
				if v := env[key]; v != "" {
					return v
				}
				return def
			})
			if replies != c.replies {
				t.Errorf("replies: got %+v, want %+v", replies, c.replies)
			}
			if templates != c.templates {
				t.Errorf("templates: got %+v, want %+v", templates, c.templates)
			}
		})
	}
}

func TestOTPSenderConfig(t *testing.T) {
	env := map[string]string{"WHATSAPP_PHONE_NUMBER_ID": "meta-number", "WHATSAPP_ACCESS_TOKEN": "meta-token",
		"WHATSAPP_OTP_TEMPLATE": "code", "WHATSAPP_OTP_TEMPLATE_LANG": "fr", "KAPSO_API_KEY": "kapso-key", "KAPSO_PHONE_NUMBER_ID": "kapso-number"}
	read := func() SenderConfig {
		return OTPSenderConfig(func(key, def string) string {
			if v := env[key]; v != "" {
				return v
			}
			return def
		})
	}
	meta := SenderConfig{BaseURL: metaBaseURL, PhoneNumberID: "meta-number", AccessToken: "meta-token", OTPTemplate: "code", OTPTemplateLang: "fr"}
	if got := read(); got != meta {
		t.Errorf("Kapso keys alone move nothing: %+v", got)
	}
	env["OTP_WHATSAPP_PROVIDER"] = "Kapso"
	kapso := SenderConfig{BaseURL: KapsoBaseURL, PhoneNumberID: "kapso-number", APIKey: "kapso-key", OTPTemplate: "code", OTPTemplateLang: "fr"}
	if got := read(); got != kapso {
		t.Errorf("kapso: %+v", got)
	}
	delete(env, "KAPSO_API_KEY")
	if got := read(); got.Configured() || got.AccessToken != "" {
		t.Errorf("an incomplete Kapso setup must not send from Meta: %+v", got)
	}
}
