package meta

import (
	"net/url"
	"testing"
)

func TestNormalizeAmount(t *testing.T) {
	cases := map[string]string{"1 299,00": "1299.00", "1.299,00": "1299.00", "1,299.00": "1299.00", "49.9": "49.90", "199": "199.00", "abc": "", "0": ""}
	for in, want := range cases {
		if got := NormalizeAmount(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestFindPrice(t *testing.T) {
	a, c := FindPrice("Super buty tylko 1 299,00 zł dziś")
	if a != "1299.00" || c != "PLN" {
		t.Fatalf("got %s %s", a, c)
	}
}

func TestParseJSONLD(t *testing.T) {
	h := `<html><head><title>X</title><meta property="og:image" content="/i.jpg">
<script type="application/ld+json">{"@graph":[{"@type":"Product","name":"Czajnik","image":["https://a/b.jpg"],"offers":{"@type":"Offer","price":"149,90","priceCurrency":"PLN"}}]}</script></head></html>`
	base, _ := url.Parse("https://sklep.pl/p/1")
	r := ParseHTML(h, base)
	if r.Title != "Czajnik" || r.Amount != "149.90" || r.Currency != "PLN" || r.Image != "https://a/b.jpg" {
		t.Fatalf("%+v", r)
	}
}

func TestParseOG(t *testing.T) {
	h := `<meta property="og:title" content="Lampa &amp; abażur"><meta property="og:image" content="/img/l.jpg"><meta property="og:price:amount" content="89.00"><meta property="og:price:currency" content="PLN">`
	base, _ := url.Parse("https://sklep.pl/p/2")
	r := ParseHTML(h, base)
	if r.Title != "Lampa & abażur" || r.Image != "https://sklep.pl/img/l.jpg" || r.Amount != "89.00" {
		t.Fatalf("%+v", r)
	}
}

func TestSSRFBlocked(t *testing.T) {
	u, _ := NormalizeURL("http://127.0.0.1:1/")
	if _, err := fetchDirect(t.Context(), u); err == nil {
		t.Fatal("oczekiwano blokady")
	}
}

func TestNormalizeURL(t *testing.T) {
	if _, err := NormalizeURL("ftp://x"); err == nil {
		t.Fatal()
	}
	if u, err := NormalizeURL("sklep.pl/x"); err != nil || u.Scheme != "https" {
		t.Fatal()
	}
}

func TestFindPriceNBSPAndPromo(t *testing.T) {
	a, c := FindPrice("## Zgarnij 75 + 75 zł w kuponach\n\nraty 0%: 146 zł\n\n56,17\u00a0zł\n")
	if a != "56.17" || c != "PLN" {
		t.Fatalf("got %s %s", a, c)
	}
}

func TestLabeledPriceWoo(t *testing.T) {
	h := `<meta property="og:title" content="X"><del><span class="woocommerce-Price-amount amount"><bdi>189,00&nbsp;zł</bdi></span></del><span class="screen-reader-text">Pierwotna cena wynosiła: 189,00&nbsp;zł.</span><ins><bdi>160,65&nbsp;zł</bdi></ins><span class="screen-reader-text">Aktualna cena wynosi: 160,65&nbsp;zł.</span>`
	r := ParseHTML(h, nil)
	if r.Amount != "160.65" || r.Currency != "PLN" {
		t.Fatalf("%+v", r)
	}
	a, _ := FindPrice("banner 100 zł kupon\nza darmo od 299 zł\nPierwotna cena wynosiła: 189,00 zł. Aktualna cena wynosi: 160,65 zł")
	if a != "160.65" {
		t.Fatal(a)
	}
}

func TestCleanTitle(t *testing.T) {
	cases := map[string]string{
		"allegro.pl": "", "Just a moment...": "", "Access Denied": "",
		"Lampka biurkowa SUPERO Na akumulator, USB-C czarny moc do 4,8 W, 5903814678845 • Cena • Opinie - Allegro": "Lampka biurkowa SUPERO Na akumulator, USB-C czarny moc do 4,8 W, 5903814678845",
		"Urban Gloves - James Hawk": "Urban Gloves - James Hawk",
	}
	for in, want := range cases {
		if got := CleanTitle(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
