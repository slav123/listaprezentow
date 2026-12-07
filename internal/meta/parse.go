package meta

import (
	"encoding/json"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// ParseHTML wyciąga OpenGraph / meta / <title> / JSON-LD z dokumentu HTML.
func ParseHTML(body string, base *url.URL) Result {
	var r Result
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return r
	}
	metas := map[string]string{}
	var titleTag string
	var ld []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "meta":
				key := attr(n, "property")
				if key == "" {
					key = attr(n, "name")
				}
				if key == "" {
					key = attr(n, "itemprop")
				}
				if c := attr(n, "content"); key != "" && c != "" {
					k := strings.ToLower(key)
					if _, ok := metas[k]; !ok {
						metas[k] = strings.TrimSpace(c)
					}
				}
			case "title":
				if titleTag == "" && n.FirstChild != nil {
					titleTag = strings.TrimSpace(n.FirstChild.Data)
				}
			case "script":
				if strings.Contains(strings.ToLower(attr(n, "type")), "ld+json") && n.FirstChild != nil {
					ld = append(ld, n.FirstChild.Data)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	first := func(keys ...string) string {
		for _, k := range keys {
			if v := metas[k]; v != "" {
				return v
			}
		}
		return ""
	}
	// JSON-LD ma pierwszeństwo dla ceny (najbardziej wiarygodne), OG dla reszty.
	for _, raw := range ld {
		var v any
		if json.Unmarshal([]byte(raw), &v) == nil {
			if p := findProduct(v); p != nil {
				r.Title = str(p["name"])
				r.Image = firstImage(p["image"])
				r.Amount, r.Currency = offerPrice(p["offers"])
				break
			}
		}
	}
	if r.Title == "" {
		r.Title = first("og:title", "twitter:title", "title")
	}
	if r.Title == "" {
		r.Title = titleTag
	}
	if r.Image == "" {
		r.Image = first("og:image", "og:image:url", "og:image:secure_url", "twitter:image", "twitter:image:src", "image")
	}
	if r.Amount == "" {
		r.Amount = NormalizeAmount(first("og:price:amount", "product:price:amount", "product:sale_price:amount", "price"))
		r.Currency = NormalizeCurrency(first("og:price:currency", "product:price:currency", "pricecurrency"))
	}
	if r.Amount == "" { // sklepy WooCommerce: "Aktualna cena wynosi: 160,65 zł" w tekście dla czytników ekranu
		r.Amount, r.Currency = LabeledPrice(html.UnescapeString(body))
	}
	r.Title = strings.TrimSpace(html.UnescapeString(r.Title))
	if r.Image != "" && base != nil {
		if u, err := base.Parse(r.Image); err == nil {
			r.Image = u.String()
		}
	}
	if r.Amount != "" && r.Currency == "" {
		r.Currency = "PLN"
	}
	return r
}

func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, k) {
			return a.Val
		}
	}
	return ""
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strings.TrimRight(strings.TrimRight(formatFloat(t), "0"), ".")
	}
	return ""
}

func formatFloat(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

func isProduct(m map[string]any) bool {
	switch t := m["@type"].(type) {
	case string:
		return strings.EqualFold(t, "Product") || strings.EqualFold(t, "ProductGroup")
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok && strings.EqualFold(s, "Product") {
				return true
			}
		}
	}
	return false
}

func findProduct(v any) map[string]any {
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if p := findProduct(x); p != nil {
				return p
			}
		}
	case map[string]any:
		if isProduct(t) {
			return t
		}
		if g, ok := t["@graph"]; ok {
			return findProduct(g)
		}
	}
	return nil
}

func firstImage(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		for _, x := range t {
			if s := firstImage(x); s != "" {
				return s
			}
		}
	case map[string]any:
		return str(t["url"])
	}
	return ""
}

func offerPrice(v any) (amount, currency string) {
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if a, c := offerPrice(x); a != "" {
				return a, c
			}
		}
	case map[string]any:
		for _, k := range []string{"price", "lowPrice"} {
			if a := NormalizeAmount(str(t[k])); a != "" {
				return a, NormalizeCurrency(str(t["priceCurrency"]))
			}
		}
		if ps, ok := t["priceSpecification"]; ok {
			return offerPrice(ps)
		}
		if o, ok := t["offers"]; ok {
			return offerPrice(o)
		}
	}
	return "", ""
}
