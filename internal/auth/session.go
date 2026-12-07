package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const CookieName = "sesja"
const TTL = 30 * 24 * time.Hour

var pinRe = regexp.MustCompile(`^\d{4}$`)

func ValidPIN(p string) bool { return pinRe.MatchString(p) }

func HashPIN(p string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPIN(hash, p string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(p)) == nil
}

// Sessions: podpisany ciasteczkiem HMAC zbiór "id:wygaśnięcie" (jedna osoba może mieć kilka list).
type Sessions struct {
	secret []byte
	secure bool
}

func New(secret []byte, secure bool) *Sessions { return &Sessions{secret, secure} }

func (s *Sessions) sign(payload string) string {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Sessions) parse(r *http.Request) map[int64]int64 {
	out := map[int64]int64{}
	c, err := r.Cookie(CookieName)
	if err != nil {
		return out
	}
	i := strings.LastIndex(c.Value, ".")
	if i < 0 {
		return out
	}
	payload, sig := c.Value[:i], c.Value[i+1:]
	if !hmac.Equal([]byte(sig), []byte(s.sign(payload))) {
		return out
	}
	now := time.Now().Unix()
	for _, part := range strings.Split(payload, ",") {
		var id, exp int64
		if _, err := fmt.Sscanf(part, "%d:%d", &id, &exp); err == nil && exp > now {
			out[id] = exp
		}
	}
	return out
}

func (s *Sessions) Authorized(r *http.Request, listID int64) bool {
	_, ok := s.parse(r)[listID]
	return ok
}

func (s *Sessions) write(w http.ResponseWriter, m map[int64]int64) {
	parts := make([]string, 0, len(m))
	for id, exp := range m {
		parts = append(parts, strconv.FormatInt(id, 10)+":"+strconv.FormatInt(exp, 10))
	}
	payload := strings.Join(parts, ",")
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: payload + "." + s.sign(payload), Path: "/",
		MaxAge: int(TTL.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.secure,
	})
}

func (s *Sessions) Grant(w http.ResponseWriter, r *http.Request, listID int64) {
	m := s.parse(r)
	m[listID] = time.Now().Add(TTL).Unix()
	s.write(w, m)
}

func (s *Sessions) Revoke(w http.ResponseWriter, r *http.Request, listID int64) {
	m := s.parse(r)
	delete(m, listID)
	s.write(w, m)
}

// Limiter: maks. 5 błędnych prób na listę w oknie 10 min.
type Limiter struct {
	mu sync.Mutex
	m  map[int64][]time.Time
}

func NewLimiter() *Limiter { return &Limiter{m: map[int64][]time.Time{}} }

const maxFails = 5
const window = 10 * time.Minute

func (l *Limiter) prune(id int64) []time.Time {
	cut := time.Now().Add(-window)
	var keep []time.Time
	for _, t := range l.m[id] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	l.m[id] = keep
	return keep
}

func (l *Limiter) Blocked(id int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.prune(id)) >= maxFails
}

func (l *Limiter) Fail(id int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.m[id] = append(l.prune(id), time.Now())
}

func (l *Limiter) Reset(id int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, id)
}
