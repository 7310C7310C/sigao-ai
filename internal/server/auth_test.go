package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/7310C7310C/sigao-ai/internal/config"
)

func testServer() *Server {
	return &Server{cfg: &config.Config{SessionSecret: strings.Repeat("s", 64), AdminUser: "admin", AdminPass: "a-strong-password-123"}}
}

func TestSessionAndCSRF(t *testing.T) {
	s := testServer()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://sigao.app/admin/login", nil)
	sid := s.issueSession(rec, req)
	if sid == "" {
		t.Fatal("empty sid")
	}
	c := rec.Result().Cookies()
	if len(c) != 1 || c[0].Name != sessionCookie || !c[0].HttpOnly || !c[0].Secure {
		t.Fatalf("unexpected cookie: %+v", c)
	}
	r2 := httptest.NewRequest(http.MethodGet, "https://sigao.app/admin/", nil)
	r2.AddCookie(c[0])
	gotSID, ok := s.parseSession(r2)
	if !ok || gotSID != sid {
		t.Fatalf("parseSession failed: ok=%v sid=%q want %q", ok, gotSID, sid)
	}
	if got := s.currentCSRF(r2); got != s.csrfForSession(sid) || got == "" {
		t.Fatalf("bad csrf: %q", got)
	}
	// Tampered signature must fail.
	bad := *c[0]
	bad.Value = bad.Value[:len(bad.Value)-1] + "0"
	if bad.Value == c[0].Value {
		bad.Value = bad.Value[:len(bad.Value)-1] + "1"
	}
	r3 := httptest.NewRequest(http.MethodGet, "https://sigao.app/admin/", nil)
	r3.AddCookie(&bad)
	if _, ok := s.parseSession(r3); ok {
		t.Fatal("tampered session accepted")
	}
}

func TestFlashRoundTrip(t *testing.T) {
	s := testServer()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "https://sigao.app/admin/import", nil)
	s.setFlash(rec, req, "导入成功", "success")
	c := rec.Result().Cookies()
	if len(c) != 1 {
		t.Fatalf("cookies=%d", len(c))
	}
	r2 := httptest.NewRequest(http.MethodGet, "https://sigao.app/admin/import", nil)
	r2.AddCookie(c[0])
	rec2 := httptest.NewRecorder()
	msg, typ := s.popFlash(rec2, r2)
	if msg != "导入成功" || typ != "success" {
		t.Fatalf("got %q %q", msg, typ)
	}
}

func TestLoginLimiter(t *testing.T) {
	l := newLoginLimiter()
	for i := 0; i < 8; i++ {
		l.fail("1.2.3.4")
	}
	if l.blockedFor("1.2.3.4") <= 0 {
		t.Fatal("expected limiter block")
	}
	if l.blockedFor("5.6.7.8") != 0 {
		t.Fatal("unexpected block for other IP")
	}
}
