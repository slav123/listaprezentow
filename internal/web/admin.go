package web

import (
	"context"
	"crypto/subtle"
	"net/http"
	"sync"
	"time"

	"listaprezentow/internal/meta"
	"listaprezentow/internal/store"
)

const adminID = -1 // specjalny identyfikator w ciasteczku sesji

type refreshJob struct {
	mu                   sync.Mutex
	Running              bool
	Mode                 string
	Total, Done, Updated int
	Failed               int
	Finished             time.Time
}

type AdminData struct {
	Enabled bool
	IsAdmin bool
	Error   string
	Job     JobView
}

type JobView struct {
	Running                      bool
	Total, Done, Updated, Failed int
	HasRun                       bool
}

func (s *Server) isAdmin(r *http.Request) bool { return s.sess.Authorized(r, adminID) }

func (s *Server) jobView() JobView {
	s.job.mu.Lock()
	defer s.job.mu.Unlock()
	j := &s.job
	return JobView{Running: j.Running, Total: j.Total, Done: j.Done, Updated: j.Updated, Failed: j.Failed, HasRun: j.Total > 0}
}

func (s *Server) adminData(r *http.Request, errMsg string) AdminData {
	return AdminData{Enabled: s.cfg.AdminCode != "", IsAdmin: s.isAdmin(r), Error: errMsg, Job: s.jobView()}
}

func (s *Server) adminPanel(w http.ResponseWriter, r *http.Request) {
	s.render(w, "admin", s.adminData(r, ""))
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AdminCode == "" {
		s.render(w, "admin", s.adminData(r, ""))
		return
	}
	if s.lim.Blocked(adminID) {
		w.WriteHeader(http.StatusTooManyRequests)
		s.render(w, "admin", s.adminData(r, "Zbyt wiele błędnych prób. Spróbuj ponownie za kilka minut."))
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.FormValue("code")), []byte(s.cfg.AdminCode)) != 1 {
		s.lim.Fail(adminID)
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.render(w, "admin", s.adminData(r, "Nieprawidłowy kod administratora."))
		return
	}
	s.lim.Reset(adminID)
	s.sess.Grant(w, r, adminID)
	// świeże ciasteczko nie jest jeszcze w r – renderujemy panel jawnie jako admin
	d := s.adminData(r, "")
	d.IsAdmin = true
	w.Header().Set("HX-Trigger", "odswiezListe")
	s.render(w, "admin", d)
}

func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request) {
	s.sess.Revoke(w, r, adminID)
	d := s.adminData(r, "")
	d.IsAdmin = false
	w.Header().Set("HX-Trigger", "odswiezListe")
	s.render(w, "admin", d)
}

// requireAdmin: przy braku sesji admina odpowiada oknem z kodem.
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if s.isAdmin(r) {
		return true
	}
	w.Header().Set("HX-Retarget", "#modal-body")
	w.Header().Set("HX-Reswap", "innerHTML")
	w.WriteHeader(http.StatusUnauthorized)
	s.render(w, "admin", s.adminData(r, "Sesja administratora wygasła. Podaj kod."))
	return false
}

// needsRefresh: brakuje ceny/zdjęcia albo tytuł to śmieć (np. "allegro.pl").
func needsRefresh(it store.Item) bool {
	return it.PriceAmount == "" || it.ImageURL == "" || it.ImageLocal == "" || meta.CleanTitle(it.Title) == ""
}

// refreshItem pobiera dane ponownie. Tytuł nadpisujemy tylko gdy obecny jest pusty/śmieciowy
// (żeby nie kasować ręcznych poprawek); cenę i zdjęcie – gdy nowa wartość jest znaleziona.
func (s *Server) refreshItem(ctx context.Context, it store.Item, all bool) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	res, err := s.ext.Extract(ctx, it.URL)
	if err != nil {
		return false, err
	}
	old := it
	if t := meta.CleanTitle(res.Title); t != "" && meta.CleanTitle(it.Title) == "" {
		it.Title = t
	}
	if res.Amount != "" && (all || it.PriceAmount == "") {
		it.PriceAmount, it.PriceCurrency = res.Amount, res.Currency
		if it.PriceCurrency == "" {
			it.PriceCurrency = "PLN"
		}
	}
	if u := httpURL(res.Image); u != "" && (all || it.ImageURL == "" || it.ImageLocal == "") {
		it.ImageURL = u
		it.ImageLocal = ""
	}
	if it.ImageURL != "" && it.ImageLocal == "" {
		if name, err := meta.CacheImage(ctx, s.imgDir, it.ImageURL); err == nil {
			it.ImageLocal = name
		}
	}
	if it == old {
		return false, nil
	}
	if res.Source != "" {
		it.Source = res.Source
	}
	return true, s.st.UpdateItemData(&it)
}

func (s *Server) adminRefresh(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	all := r.FormValue("mode") == "all"
	s.job.mu.Lock()
	if s.job.Running {
		s.job.mu.Unlock()
		s.render(w, "adminstatus", s.jobView())
		return
	}
	items, err := s.st.AllItems()
	if err != nil {
		s.job.mu.Unlock()
		s.fail(w, 500, "Błąd serwera")
		return
	}
	var todo []store.Item
	for _, it := range items {
		if all || needsRefresh(it) {
			todo = append(todo, it)
		}
	}
	s.job.Running, s.job.Total, s.job.Done, s.job.Updated, s.job.Failed = len(todo) > 0, len(todo), 0, 0, 0
	s.job.mu.Unlock()
	if len(todo) > 0 {
		go s.runRefresh(todo, all)
	}
	s.render(w, "adminstatus", s.jobView())
}

func (s *Server) runRefresh(todo []store.Item, all bool) {
	sem := make(chan struct{}, 2) // max 2 równoległe pobrania (oszczędzamy limity Jina/Firecrawl)
	var wg sync.WaitGroup
	for _, it := range todo {
		wg.Add(1)
		sem <- struct{}{}
		go func(it store.Item) {
			defer wg.Done()
			defer func() { <-sem }()
			changed, err := s.refreshItem(context.Background(), it, all)
			s.job.mu.Lock()
			s.job.Done++
			if err != nil {
				s.job.Failed++
			} else if changed {
				s.job.Updated++
			}
			s.job.mu.Unlock()
		}(it)
	}
	wg.Wait()
	s.job.mu.Lock()
	s.job.Running = false
	s.job.Finished = time.Now()
	s.job.mu.Unlock()
}

func (s *Server) adminStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	v := s.jobView()
	if !v.Running && v.HasRun {
		w.Header().Set("HX-Trigger", "odswiezListe")
	}
	s.render(w, "adminstatus", v)
}

func (s *Server) adminRefreshItem(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	iid, ok := pathID(r, "iid")
	if !ok {
		s.fail(w, 404, "Nie znaleziono")
		return
	}
	it, err := s.st.Item(iid)
	if err != nil {
		s.fail(w, 404, "Nie znaleziono prezentu")
		return
	}
	if _, err := s.refreshItem(r.Context(), *it, true); err != nil {
		s.fail(w, 502, "Nie udało się pobrać danych")
		return
	}
	lv, err := s.listView(r, it.ListID)
	if err != nil {
		s.fail(w, 500, "Błąd serwera")
		return
	}
	w.Header().Set("HX-Retarget", "#list-view")
	w.Header().Set("HX-Reswap", "outerHTML")
	s.render(w, "list", lv)
}
