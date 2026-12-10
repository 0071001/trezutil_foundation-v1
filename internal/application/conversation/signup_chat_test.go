package conversation

import (
	"context"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/application/signup"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakeSignup struct {
	account signup.Account
	calls   []string
}

func (f *fakeSignup) Account(context.Context, string) (*signup.Account, error) {
	a := f.account
	return &a, nil
}
func (f *fakeSignup) SetName(_ context.Context, _, name string) error {
	if _, err := signup.CheckName(name); err != nil {
		return err
	}
	f.calls = append(f.calls, "name:"+name)
	return nil
}
func (f *fakeSignup) RegisterSupplier(_ context.Context, _, business, area, activity string) error {
	f.calls = append(f.calls, "register:"+business+"/"+area+"/"+activity)
	return nil
}
func (f *fakeSignup) OpenShop(context.Context, string) error {
	f.calls = append(f.calls, "shop")
	return nil
}

func signupTalk(desk *fakeSignup) func(string) *domain.ConversationResponse {
	p := NewConversationProcessor(ProcessorConfig{WebURL: "https://trezutil.test"}).WithSignup(desk)
	cx := &domain.ConversationContext{Language: "fr"}
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	return func(text string) *domain.ConversationResponse {
		r, handled := p.signupChat(ctx, &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}, cx,
			&ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp, Actor: domain.NewCommerceActor("u1", domain.ActorTypeCustomer)})
		if !handled {
			return nil
		}
		return r.Response
	}
}

func TestRegisteringASupplierOnWhatsApp(t *testing.T) {
	desk := &fakeSignup{}
	say := signupTalk(desk)
	r := say("inscription")
	must(t, r, "Ce numéro")
	if choices(r) != "Acheter|Vendre" {
		t.Fatalf("choices: %s", choices(r))
	}
	must(t, say("Vendre"), "nom de votre entreprise")
	must(t, say("Quincaillerie Mbala"), "commune")
	// A question in the middle goes its way, and the registration waits.
	if say("c’est gratuit ?") != nil {
		t.Fatal("a question was taken for a commune")
	}
	must(t, say("Limete"), "Que vendez-vous")
	r = say("ciment et fers")
	must(t, r, "Quincaillerie Mbala", "Limete", "ciment et fers", "https://trezutil.test/legal/fournisseurs")
	if len(desk.calls) != 0 {
		t.Fatalf("registered before the yes: %v", desk.calls)
	}
	must(t, say("Oui"), "inscrite", "pas encore vérifiée", "https://trezutil.test/supplier")
	if strings.Join(desk.calls, "|") != "register:Quincaillerie Mbala/Limete/ciment et fers" {
		t.Fatalf("calls: %v", desk.calls)
	}
	if say("oui") != nil {
		t.Fatal("registration is over")
	}
}

func TestRegisteringABuyerAndCancelling(t *testing.T) {
	desk := &fakeSignup{}
	say := signupTalk(desk)
	say("je veux m'inscrire")
	must(t, say("1"), "prénom et votre nom", "https://trezutil.test/legal/conditions")
	must(t, say("42"), "prénom")
	must(t, say("Awa Kabeya"), "Awa Kabeya", "compte est prêt")
	if strings.Join(desk.calls, "|") != "name:Awa Kabeya" {
		t.Fatalf("calls: %v", desk.calls)
	}

	desk = &fakeSignup{}
	say = signupTalk(desk)
	say("devenir fournisseur")
	say("Chez Maman Lili")
	must(t, say("annuler"), "rien n’a été enregistré")
	if say("Gombe") != nil || len(desk.calls) != 0 {
		t.Fatal("cancelled")
	}
}

func TestAnExistingBusinessIsNotRegisteredTwice(t *testing.T) {
	desk := &fakeSignup{account: signup.Account{OrganizationID: "o1", Business: "Mbala SARL", HasShop: true}}
	must(t, signupTalk(desk)("devenir vendeur"), "déjà inscrite")

	desk = &fakeSignup{account: signup.Account{OrganizationID: "o1", Business: "Mbala SARL"}}
	say := signupTalk(desk)
	must(t, say("créer ma boutique"), "pas encore de boutique")
	must(t, say("Oui"), "boutique est ouverte")
	if strings.Join(desk.calls, "|") != "shop" {
		t.Fatalf("calls: %v", desk.calls)
	}
}

func TestWhatDoesNotAskToRegister(t *testing.T) {
	say := signupTalk(&fakeSignup{})
	for _, text := range []string{"je veux vendre", "publier", "je cherche un vendeur de ciment", "inscription à l’école de mon fils"} {
		if say(text) != nil {
			t.Errorf("%q was taken for a registration", text)
		}
	}
}
