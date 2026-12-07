package meta

import (
	"regexp"
	"strconv"
	"strings"
)

var currencyAliases = map[string]string{
	"zł": "PLN", "zl": "PLN", "pln": "PLN", "€": "EUR", "eur": "EUR", "$": "USD", "usd": "USD", "£": "GBP", "gbp": "GBP",
}

// NormalizeAmount zamienia "1 299,00" / "1.299,00" / "1,299.00" / 1299 na "1299.00".
func NormalizeAmount(s string) string {
	s = strings.TrimSpace(strings.NewReplacer(" ", "", " ", "", " ", "").Replace(s))
	if s == "" {
		return ""
	}
	lastComma, lastDot := strings.LastIndex(s, ","), strings.LastIndex(s, ".")
	switch {
	case lastComma >= 0 && lastDot >= 0:
		if lastComma > lastDot { // 1.299,00
			s = strings.ReplaceAll(s, ".", "")
			s = strings.Replace(s, ",", ".", 1)
		} else { // 1,299.00
			s = strings.ReplaceAll(s, ",", "")
		}
	case lastComma >= 0:
		if len(s)-lastComma-1 == 3 && strings.Count(s, ",") >= 1 && lastComma > 0 && !strings.Contains(s[lastComma+1:], ".") && len(s) > 4 {
			s = strings.ReplaceAll(s, ",", "") // 1,299 jako tysiące
		} else {
			s = strings.ReplaceAll(s, ",", ".")
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return ""
	}
	return strconv.FormatFloat(f, 'f', 2, 64)
}

func NormalizeCurrency(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if c, ok := currencyAliases[s]; ok {
		return c
	}
	return strings.ToUpper(s)
}

var priceRe = regexp.MustCompile(`(?i)(\d{1,3}(?:[ \x{00a0}.]\d{3})+(?:,\d{1,2})?|\d+(?:[,.]\d{1,2})?)[\s\x{00a0}\x{202f}]*(zł|zl|pln|€|eur|\$|usd|£|gbp)`)

// promoWords oznaczają kwoty, które nie są ceną produktu (kupony, raty, kredyt).
var promoWords = append(skipContexts, "kupon", "kredyt", "rata", "raty", "rat ", "zniżk", "rabat", "cashback", "dostaw", "wysyłk")

func promoContext(text string, start, end int) bool {
	// kontekst ograniczony do tej samej linii
	from := strings.LastIndex(text[:start], "\n") + 1
	if from < start-80 {
		from = start - 80
	}
	to := end + strings.Index(text[end:]+"\n", "\n")
	if to > end+40 {
		to = end + 40
	}
	w := strings.ToLower(text[from:to])
	if start >= 2 && strings.HasPrefix(text[start-2:start], "![") {
		return true // alt tekstu obrazka, np. ![75+75 zł](...)
	}
	for _, p := range promoWords {
		if strings.Contains(w, p) {
			return true
		}
	}
	return false
}

var labeledRe = regexp.MustCompile(`(?i)(?:aktualna cena wynosi|aktualna cena|cena promocyjna|current price is)[\s:]*(\d{1,3}(?:[ \x{00a0}.]\d{3})+(?:,\d{1,2})?|\d+(?:[,.]\d{1,2})?)[\s\x{00a0}\x{202f}]*(zł|zl|pln|€|eur|\$|usd|£|gbp)`)

// LabeledPrice szuka ceny z jednoznaczną etykietą ("Aktualna cena wynosi: 160,65 zł").
func LabeledPrice(text string) (amount, currency string) {
	if m := labeledRe.FindStringSubmatch(text); m != nil {
		if a := NormalizeAmount(m[1]); a != "" {
			return a, NormalizeCurrency(m[2])
		}
	}
	return "", ""
}

// skipContexts: kwoty, które na pewno nie są ceną produktu.
var skipContexts = []string{"pierwotna cena", "najniższa cena", "cena z 30 dni", "za darmo od", "darmowa dostawa", "darmowy odbiór", "od momentu wysyłki", "za pobraniem"}

// FindPrice szuka ceny w tekście (np. markdown ze scrapera); najpierw ceny z etykietą.
func FindPrice(text string) (amount, currency string) {
	if a, c := LabeledPrice(text); a != "" {
		return a, c
	}
	for _, idx := range priceRe.FindAllStringSubmatchIndex(text, 60) {
		if promoContext(text, idx[0], idx[1]) {
			continue
		}
		if a := NormalizeAmount(text[idx[2]:idx[3]]); a != "" {
			return a, NormalizeCurrency(text[idx[4]:idx[5]])
		}
	}
	return "", ""
}
