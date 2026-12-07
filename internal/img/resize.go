package img

import (
	"net/url"
	"strconv"
)

// Thumb buduje adres miniatury przez resize.xyz (crop z zachowaniem proporcji).
func Thumb(base, src string, w, h int) string {
	if src == "" || base == "" {
		return src
	}
	q := url.Values{}
	q.Set("type", "auto")
	q.Set("width", strconv.Itoa(w))
	q.Set("height", strconv.Itoa(h))
	q.Set("gravity", "smart")
	q.Set("url", src)
	return base + "?" + q.Encode()
}
