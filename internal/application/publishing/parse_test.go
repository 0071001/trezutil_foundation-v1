package publishing

import "testing"

func TestParseReadsWhatASellerWrites(t *testing.T) {
	cases := []struct {
		in   string
		want Fields
	}{
		{"Ciment Lafarge 50kg, sac neuf. 12 $ stock 40", Fields{Title: "Ciment Lafarge 50kg", Description: "sac neuf.", Price: 12, Currency: "USD", Quantity: 40}},
		{"Téléphone Samsung A15\n128 Go, très bon état\nPrix 150 dollars négociable", Fields{Title: "Téléphone Samsung A15", Description: "128 Go, très bon état", Price: 150, Currency: "USD", Negotiable: true}},
		{"Je vends un canapé 3 places 450.000 FC", Fields{Title: "Un canapé 3 places", Price: 450000, Currency: "CDF"}},
		{"Réparation de climatiseur à domicile - 30$", Fields{Title: "Réparation de climatiseur à domicile", Price: 30, Currency: "USD", Service: true}},
		{"Riz parfumé 25 kg à 40,50 USD", Fields{Title: "Riz parfumé 25 kg", Price: 40.5, Currency: "USD"}},
		{"Chaussures de sport pointure 42, 8 pièces", Fields{Title: "Chaussures de sport pointure 42", Quantity: 8}},
		{"Plomberie, installation de chauffe-eau. Prix : 80", Fields{Title: "Plomberie, installation de chauffe-eau", Price: 80, Service: true}},
	}
	for _, c := range cases {
		got := Parse(c.in)
		if got != c.want {
			t.Errorf("%q\n got  %+v\n want %+v", c.in, got, c.want)
		}
	}
}

func TestParseOfNothingUsefulGivesNothing(t *testing.T) {
	if got := Parse("   "); got != (Fields{}) {
		t.Errorf("%+v", got)
	}
	if got := Parse("12 $"); got.Title != "" || got.Price != 12 {
		t.Errorf("a price alone has no title: %+v", got)
	}
}

func TestMergeKeepsWhatWasSaidAndTakesWhatIsNew(t *testing.T) {
	draft := Parse("Ciment Lafarge 50kg, sac neuf")
	draft = draft.Merge(Parse("12 $"))
	draft = draft.Merge(Parse("négociable, stock 40"))
	if draft.Title != "Ciment Lafarge 50kg" || draft.Price != 12 || draft.Currency != "USD" || !draft.Negotiable || draft.Quantity != 40 {
		t.Errorf("%+v", draft)
	}
	if again := draft.Merge(Parse("15 $")); again.Price != 15 || again.Title != draft.Title {
		t.Errorf("a new price replaces the old one: %+v", again)
	}
}
