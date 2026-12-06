package whatsapp

import (
	"context"
	"strings"
	"testing"
)

func TestCapInboundTextCutsAnAbsurdMessageButNotARealOne(t *testing.T) {
	long := strings.Repeat("é", 10_000)
	if got := []rune(capInboundText(long)); len(got) != maxInboundText {
		t.Fatalf("cut to %d runes, want %d", len(got), maxInboundText)
	}
	if capInboundText("Ciment 50 kg, 12 $") != "Ciment 50 kg, 12 $" {
		t.Fatal("a normal message was changed")
	}
}

func TestPublicMediaOnlyRefusesAddressesInsideOurNetwork(t *testing.T) {
	for _, raw := range []string{
		"https://127.0.0.1/x", "https://10.1.2.3/x", "https://192.168.0.9/x", "https://172.20.0.5/x",
		"https://169.254.169.254/latest/meta-data", "https://[::1]/x", "http://8.8.8.8/x", "ftp://8.8.8.8/x", "/relative", "",
	} {
		if err := checkPublicMediaURL(context.Background(), raw); err == nil {
			t.Errorf("%q was accepted", raw)
		}
	}
	if err := checkPublicMediaURL(context.Background(), "https://8.8.8.8/media/abc"); err != nil {
		t.Errorf("a public https address was refused: %v", err)
	}
}

func TestProductionSetsPublicMediaOnlyAndOtherEnvironmentsDoNot(t *testing.T) {
	get := func(env string) func(string, string) string {
		return func(key, def string) string {
			if key == "APP_ENV" {
				return env
			}
			return def
		}
	}
	if r, _ := ConversationSenderConfigs(get("production")); !r.PublicMediaOnly {
		t.Error("production must refuse private media addresses")
	}
	if r, _ := ConversationSenderConfigs(get("staging")); r.PublicMediaOnly {
		t.Error("an emulator on a private address must keep working outside production")
	}
}
