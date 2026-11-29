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
