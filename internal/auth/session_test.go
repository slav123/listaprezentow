package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func roundtrip(s *Sessions, rr *httptest.ResponseRecorder) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	for _, c := range rr.Result().Cookies() {
		r.AddCookie(c)
	}
	return r
}

func TestSession(t *testing.T) {
	s := New([]byte("sekret"), false)
	rr := httptest.NewRecorder()
	s.Grant(rr, httptest.NewRequest("GET", "/", nil), 3)
	r := roundtrip(s, rr)
	if !s.Authorized(r, 3) || s.Authorized(r, 4) {
		t.Fatal("autoryzacja")
	}
	c := rr.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatal("flagi ciasteczka")
	}
	// manipulacja
	bad := httptest.NewRequest("GET", "/", nil)
	bad.AddCookie(&http.Cookie{Name: CookieName, Value: "3:9999999999,4:9999999999." + "AAAA"})
	if s.Authorized(bad, 3) {
		t.Fatal("sfałszowane ciasteczko zaakceptowane")
	}
	// kilka list + revoke
	rr2 := httptest.NewRecorder()
	s.Grant(rr2, r, 4)
	r2 := roundtrip(s, rr2)
	if !s.Authorized(r2, 3) || !s.Authorized(r2, 4) {
		t.Fatal("dwie listy")
	}
	rr3 := httptest.NewRecorder()
	s.Revoke(rr3, r2, 3)
	if s.Authorized(roundtrip(s, rr3), 3) {
		t.Fatal("revoke")
	}
}

func TestPINAndLimiter(t *testing.T) {
	h, _ := HashPIN("1234")
	if !CheckPIN(h, "1234") || CheckPIN(h, "1235") {
		t.Fatal()
	}
	if ValidPIN("12a4") || ValidPIN("123") || !ValidPIN("0000") {
		t.Fatal()
	}
	l := NewLimiter()
	for i := 0; i < 5; i++ {
		l.Fail(1)
	}
	if !l.Blocked(1) || l.Blocked(2) {
		t.Fatal()
	}
	l.Reset(1)
	if l.Blocked(1) {
		t.Fatal()
	}
}
