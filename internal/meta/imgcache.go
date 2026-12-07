package meta

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	_ "image/gif"
	_ "image/png"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const thumbSize = 480

var ImgNameRe = regexp.MustCompile(`^[a-f0-9]{16}\.jpg$`)

// CacheImage pobiera zdjęcie, kadruje do kwadratu 480x480 i zapisuje jako JPEG w dir.
// Zwraca nazwę pliku. Przy braku pliku w cache pobiera ponownie.
func CacheImage(ctx context.Context, dir, src string) (string, error) {
	u, err := url.Parse(src)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", ErrBadURL
	}
	sum := sha1.Sum([]byte(src))
	name := hex.EncodeToString(sum[:8]) + ".jpg"
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err == nil {
		return name, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", src, nil)
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp,image/*;q=0.8")
	resp, err := safeClient(15 * time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("zdjęcie: status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
	if err != nil {
		return "", err
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return "", fmt.Errorf("zdjęcie: %w", err)
	}
	// kadr do kwadratu (środek) i skalowanie
	bd := im.Bounds()
	side := bd.Dx()
	if bd.Dy() < side {
		side = bd.Dy()
	}
	x0, y0 := bd.Min.X+(bd.Dx()-side)/2, bd.Min.Y+(bd.Dy()-side)/2
	out := image.NewRGBA(image.Rect(0, 0, thumbSize, thumbSize))
	// białe tło pod przezroczystością
	for i := range out.Pix {
		out.Pix[i] = 0xff
	}
	xdraw.CatmullRom.Scale(out, out.Bounds(), im, image.Rect(x0, y0, x0+side, y0+side), xdraw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 82}); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return name, nil
}
