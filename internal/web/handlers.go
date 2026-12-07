package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"listaprezentow/internal/auth"
	"listaprezentow/internal/config"
	"listaprezentow/internal/img"
	"listaprezentow/internal/meta"
	"listaprezentow/internal/store"
)

//go:embed templates/*.html
var tplFS embed.FS

//go:embed static
var staticFS embed.FS

type Server struct {
	cfg    *config.Config
	st     store.Store
	sess   *auth.Sessions
	lim    *auth.Limiter
	ext    *meta.Extractor
	tpl    *template.Template
	imgDir string
	job    refreshJob
}

func New(cfg *config.Config, st store.Store) (*Server, error) {
	s := &Server{
		cfg: cfg, st: st,
		sess:   auth.New(cfg.Secret, cfg.SecureCookie),
		lim:    auth.NewLimiter(),
		ext:    &meta.Extractor{FirecrawlKey: cfg.FirecrawlKey, JinaKey: cfg.JinaKey},
		imgDir: filepath.Join(filepath.Dir(cfg.DBPath), "img"),
	}
	funcs := template.FuncMap{
		"price": formatPrice,
		"thumb": func(src string) string { return img.Thumb(cfg.ResizeURLBase, src, 480, 480) },
	}
	t, err := template.New("").Funcs(funcs).ParseFS(tplFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s.tpl = t
	return s, nil
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheStatic(http.FileServer(http.FS(sub)))))
	mux.HandleFunc("GET /img/{name}", s.serveImage)
	mux.HandleFunc("GET /admin", s.adminPanel)
	mux.HandleFunc("POST /admin/login", s.adminLogin)
	mux.HandleFunc("POST /admin/logout", s.adminLogout)
	mux.HandleFunc("POST /admin/refresh", s.adminRefresh)
	mux.HandleFunc("GET /admin/status", s.adminStatus)
	mux.HandleFunc("POST /admin/items/{iid}/refresh", s.adminRefreshItem)
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /nowa", s.newListForm)
	mux.HandleFunc("POST /lists", s.createList)
	mux.HandleFunc("GET /lists/{id}", s.showList)
	mux.HandleFunc("GET /lists/{id}/pin", s.pinForm)
	mux.HandleFunc("POST /lists/{id}/auth", s.authenticate)
	mux.HandleFunc("POST /lists/{id}/logout", s.logout)
	mux.HandleFunc("POST /lists/{id}/preview", s.preview)
	mux.HandleFunc("POST /lists/{id}/items", s.addItem)
	mux.HandleFunc("DELETE /lists/{id}/items/{iid}", s.deleteItem)
	return secureHeaders(mux)
}

func cacheStatic(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

func secureHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		h.ServeHTTP(w, r)
	})
}

// ---- widoki ----

type ListView struct {
	List  *store.List
	Items []store.Item
	Owner bool
	Admin bool
}

type PageData struct {
	Lists   []store.List
	Current *ListView
}

type FormData struct {
	ListID int64
	Name   string
	Error  string
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tpl.ExecuteTemplate(w, name, data); err != nil {
		log.Println("szablon:", name, err)
	}
}

func (s *Server) fail(w http.ResponseWriter, code int, msg string) {
	http.Error(w, msg, code)
}

func (s *Server) listView(r *http.Request, id int64) (*ListView, error) {
	l, err := s.st.List(id)
	if err != nil {
		return nil, err
	}
	items, err := s.st.Items(id)
	if err != nil {
		return nil, err
	}
	return &ListView{List: l, Items: items, Owner: s.sess.Authorized(r, id), Admin: s.isAdmin(r)}, nil
}

func pathID(r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	lists, err := s.st.Lists()
	if err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	data := PageData{Lists: lists}
	id, _ := strconv.ParseInt(r.URL.Query().Get("l"), 10, 64)
	if id == 0 && len(lists) > 0 {
		id = lists[0].ID
	}
	if id > 0 {
		if lv, err := s.listView(r, id); err == nil {
			data.Current = lv
		}
	}
	s.render(w, "page", data)
}

func (s *Server) showList(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.fail(w, 404, "Nie znaleziono")
		return
	}
	lv, err := s.listView(r, id)
	if err != nil {
		s.fail(w, 404, "Nie znaleziono listy")
		return
	}
	s.render(w, "list", lv)
}

func (s *Server) newListForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, "newlist", FormData{})
}

func (s *Server) createList(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	pin, pin2 := r.FormValue("pin"), r.FormValue("pin2")
	bad := func(msg string) {
		w.Header().Set("HX-Retarget", "#modal-body")
		w.Header().Set("HX-Reswap", "innerHTML")
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.render(w, "newlist", FormData{Name: name, Error: msg})
	}
	switch {
	case name == "" || utf8.RuneCountInString(name) > 40:
		bad("Podaj imię (maksymalnie 40 znaków).")
		return
	case !auth.ValidPIN(pin):
		bad("Kod musi składać się z dokładnie 4 cyfr.")
		return
	case pin != pin2:
		bad("Kody nie są takie same.")
		return
	}
	hash, err := auth.HashPIN(pin)
	if err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	l, err := s.st.CreateList(name, hash)
	if errors.Is(err, store.ErrNameTaken) {
		bad("Lista o takim imieniu już istnieje.")
		return
	} else if err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	s.sess.Grant(w, r, l.ID)
	w.Header().Set("HX-Redirect", "/?l="+strconv.FormatInt(l.ID, 10))
}

func (s *Server) pinForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.fail(w, 404, "Nie znaleziono")
		return
	}
	l, err := s.st.List(id)
	if err != nil {
		s.fail(w, 404, "Nie znaleziono listy")
		return
	}
	s.render(w, "pin", FormData{ListID: l.ID, Name: l.Name})
}

// pinModal odpowiada 401 + modalem z prośbą o kod (wygasłe/brakujące ciasteczko).
func (s *Server) pinModal(w http.ResponseWriter, l *store.List, errMsg string, code int) {
	w.Header().Set("HX-Retarget", "#modal-body")
	w.Header().Set("HX-Reswap", "innerHTML")
	w.WriteHeader(code)
	s.render(w, "pin", FormData{ListID: l.ID, Name: l.Name, Error: errMsg})
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.fail(w, 404, "Nie znaleziono")
		return
	}
	l, err := s.st.List(id)
	if err != nil {
		s.fail(w, 404, "Nie znaleziono listy")
		return
	}
	if s.lim.Blocked(id) {
		s.pinModal(w, l, "Zbyt wiele błędnych prób. Spróbuj ponownie za kilka minut.", http.StatusTooManyRequests)
		return
	}
	if !auth.CheckPIN(l.PinHash, r.FormValue("pin")) {
		s.lim.Fail(id)
		s.pinModal(w, l, "Nieprawidłowy kod. Spróbuj ponownie.", http.StatusUnprocessableEntity)
		return
	}
	s.lim.Reset(id)
	s.sess.Grant(w, r, id)
	lv, err := s.listView(r, id)
	if err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	lv.Owner = true
	w.Header().Set("HX-Retarget", "#list-view")
	w.Header().Set("HX-Reswap", "outerHTML")
	w.Header().Set("HX-Trigger", "zamknijModal")
	s.render(w, "list", lv)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.fail(w, 404, "Nie znaleziono")
		return
	}
	s.sess.Revoke(w, r, id)
	lv, err := s.listView(r, id)
	if err != nil {
		s.fail(w, 404, "Nie znaleziono listy")
		return
	}
	lv.Owner = false
	s.render(w, "list", lv)
}

// requireOwner: zwraca listę, jeśli sesja jest ważna; w przeciwnym razie odpowiada modalem z kodem.
func (s *Server) requireOwner(w http.ResponseWriter, r *http.Request) *store.List {
	id, ok := pathID(r, "id")
	if !ok {
		s.fail(w, 404, "Nie znaleziono")
		return nil
	}
	l, err := s.st.List(id)
	if err != nil {
		s.fail(w, 404, "Nie znaleziono listy")
		return nil
	}
	if !s.sess.Authorized(r, id) {
		s.pinModal(w, l, "Sesja wygasła. Podaj 4-cyfrowy kod, aby kontynuować.", http.StatusUnauthorized)
		return nil
	}
	return l
}

type PreviewData struct {
	ListID   int64
	URL      string
	Title    string
	Image    string
	Amount   string
	Currency string
	Source   string
	Error    string
	Notes    []string
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	l := s.requireOwner(w, r)
	if l == nil {
		return
	}
	raw := r.FormValue("url")
	u, err := meta.NormalizeURL(raw)
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.render(w, "preview", PreviewData{ListID: l.ID, URL: raw, Error: "Podaj poprawny adres strony (zaczynający się od http:// lub https://)."})
		return
	}
	res, _ := s.ext.Extract(r.Context(), u.String())
	pd := PreviewData{ListID: l.ID, URL: u.String(), Title: res.Title, Image: res.Image, Amount: res.Amount, Currency: res.Currency, Source: res.Source}
	if pd.Currency == "" {
		pd.Currency = "PLN"
	}
	if res.Title == "" {
		pd.Notes = append(pd.Notes, "Nie udało się pobrać nazwy – wpisz ją ręcznie.")
	}
	if res.Amount == "" {
		pd.Notes = append(pd.Notes, "Nie znaleźliśmy ceny – możesz ją uzupełnić (lub zostawić pustą).")
	}
	if res.Image == "" {
		pd.Notes = append(pd.Notes, "Nie znaleźliśmy zdjęcia – wklej adres obrazka lub zostaw puste.")
	}
	s.render(w, "preview", pd)
}

func httpURL(s string) string {
	s = strings.TrimSpace(s)
	if u, err := url.Parse(s); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		return u.String()
	}
	return ""
}

func (s *Server) addItem(w http.ResponseWriter, r *http.Request) {
	l := s.requireOwner(w, r)
	if l == nil {
		return
	}
	pd := PreviewData{
		ListID: l.ID, URL: strings.TrimSpace(r.FormValue("url")), Title: strings.TrimSpace(r.FormValue("title")),
		Image: strings.TrimSpace(r.FormValue("image")), Amount: strings.TrimSpace(r.FormValue("amount")),
		Currency: meta.NormalizeCurrency(r.FormValue("currency")), Source: r.FormValue("source"),
	}
	bad := func(msg string) {
		pd.Error = msg
		w.Header().Set("HX-Retarget", "#preview")
		w.Header().Set("HX-Reswap", "innerHTML")
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.render(w, "preview", pd)
	}
	link := httpURL(pd.URL)
	if link == "" {
		bad("Adres strony jest nieprawidłowy.")
		return
	}
	if pd.Title == "" || utf8.RuneCountInString(pd.Title) > 200 {
		bad("Podaj nazwę prezentu (maksymalnie 200 znaków).")
		return
	}
	amount := ""
	if pd.Amount != "" {
		if amount = meta.NormalizeAmount(pd.Amount); amount == "" {
			bad("Cena jest nieprawidłowa – użyj np. 129,99.")
			return
		}
	}
	cur := pd.Currency
	if cur == "" || len(cur) > 5 {
		cur = "PLN"
	}
	it := &store.Item{ListID: l.ID, URL: link, Title: pd.Title, PriceAmount: amount, PriceCurrency: cur, ImageURL: httpURL(pd.Image), Source: pd.Source}
	if amount == "" {
		it.PriceCurrency = ""
	}
	if it.ImageURL != "" {
		if name, err := meta.CacheImage(r.Context(), s.imgDir, it.ImageURL); err == nil {
			it.ImageLocal = name
		} else {
			log.Println("cache zdjęcia:", err)
		}
	}
	if err := s.st.AddItem(it); err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	lv, err := s.listView(r, l.ID)
	if err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	w.Header().Set("HX-Retarget", "#list-view")
	w.Header().Set("HX-Reswap", "outerHTML")
	s.render(w, "list", lv)
}

func (s *Server) deleteItem(w http.ResponseWriter, r *http.Request) {
	l := s.requireOwner(w, r)
	if l == nil {
		return
	}
	iid, ok := pathID(r, "iid")
	if !ok {
		s.fail(w, 404, "Nie znaleziono")
		return
	}
	if err := s.st.DeleteItem(l.ID, iid); err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	lv, err := s.listView(r, l.ID)
	if err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	w.Header().Set("HX-Retarget", "#list-view")
	w.Header().Set("HX-Reswap", "outerHTML")
	s.render(w, "list", lv)
}

// formatPrice: "1299.00","PLN" → "1 299,00 zł"
func formatPrice(amount, cur string) string {
	if amount == "" {
		return ""
	}
	parts := strings.SplitN(amount, ".", 2)
	ip, fp := parts[0], "00"
	if len(parts) == 2 {
		fp = parts[1]
	}
	var b strings.Builder
	for i, c := range ip {
		if i > 0 && (len(ip)-i)%3 == 0 {
			b.WriteString(" ")
		}
		b.WriteRune(c)
	}
	sym := map[string]string{"PLN": "zł", "EUR": "€", "USD": "$", "GBP": "£"}[cur]
	if sym == "" {
		sym = cur
	}
	return fmt.Sprintf("%s,%s %s", b.String(), fp, sym)
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !meta.ImgNameRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, filepath.Join(s.imgDir, name))
}

// BackfillImages pobiera lokalne kopie zdjęć dla starych prezentów.
func (s *Server) BackfillImages() {
	items, err := s.st.ItemsMissingLocalImage()
	if err != nil {
		log.Println("backfill:", err)
		return
	}
	for _, it := range items {
		name, err := meta.CacheImage(context.Background(), s.imgDir, it.ImageURL)
		if err != nil {
			log.Println("backfill zdjęcia", it.ID, err)
			continue
		}
		s.st.SetImageLocal(it.ID, name)
	}
}
