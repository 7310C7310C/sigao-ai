package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/render"
)

const (
	sessionCookie = "sigao_admin"
	flashCookie   = "sigao_flash"
	sessionTTL    = 12 * time.Hour
)

func (s *Server) mac(parts ...string) string {
	m := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	for _, p := range parts {
		m.Write([]byte(p))
		m.Write([]byte{0})
	}
	return hex.EncodeToString(m.Sum(nil))
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}

func (s *Server) issueSession(w http.ResponseWriter, r *http.Request) string {
	sid := randomToken(16)
	exp := time.Now().Add(sessionTTL).Unix()
	payload := "v1." + strconv.FormatInt(exp, 10) + "." + sid
	sig := s.mac("session", payload)
	v := payload + "." + sig
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    v,
		Path:     "/admin",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	return sid
}

func (s *Server) clearSession(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/admin",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) parseSession(r *http.Request) (sid string, ok bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return "", false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 4 || parts[0] != "v1" {
		return "", false
	}
	payload := strings.Join(parts[:3], ".")
	if !hmac.Equal([]byte(parts[3]), []byte(s.mac("session", payload))) {
		return "", false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return "", false
	}
	return parts[2], true
}

func (s *Server) loggedIn(r *http.Request) bool {
	_, ok := s.parseSession(r)
	return ok
}

func (s *Server) csrfForSession(sid string) string {
	return s.mac("csrf", sid)
}

func (s *Server) loginCSRF() string {
	return s.mac("login-csrf")
}

func (s *Server) currentCSRF(r *http.Request) string {
	sid, ok := s.parseSession(r)
	if !ok {
		return ""
	}
	return s.csrfForSession(sid)
}

func (s *Server) checkCSRF(r *http.Request) bool {
	want := s.currentCSRF(r)
	if want == "" {
		return false
	}
	got := r.PostFormValue("csrf")
	return hmac.Equal([]byte(strings.TrimSpace(got)), []byte(want))
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func requestIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if first, _, ok := strings.Cut(xff, ","); ok {
			return strings.TrimSpace(first)
		}
		return strings.TrimSpace(xff)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

type loginLimiter struct {
	mu      sync.Mutex
	entries map[string]*loginEntry
}

type loginEntry struct {
	fails   int
	first   time.Time
	blocked time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{entries: map[string]*loginEntry{}}
}

func (l *loginLimiter) blockedFor(ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[ip]
	if e == nil {
		return 0
	}
	if d := time.Until(e.blocked); d > 0 {
		return d
	}
	if time.Since(e.first) > 15*time.Minute {
		delete(l.entries, ip)
	}
	return 0
}

func (l *loginLimiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[ip]
	if e == nil || time.Since(e.first) > 15*time.Minute {
		e = &loginEntry{first: time.Now()}
		l.entries[ip] = e
	}
	e.fails++
	if e.fails >= 8 {
		e.blocked = time.Now().Add(15 * time.Minute)
	}
	// Opportunistic cleanup.
	if len(l.entries) > 5000 {
		now := time.Now()
		for k, v := range l.entries {
			if now.Sub(v.first) > 30*time.Minute && now.After(v.blocked) {
				delete(l.entries, k)
			}
		}
	}
}

func (l *loginLimiter) success(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, ip)
}

func (s *Server) setFlash(w http.ResponseWriter, r *http.Request, msg, typ string) {
	if len(msg) > 600 {
		msg = msg[:600]
	}
	switch typ {
	case "success", "error", "warning", "info":
	default:
		typ = "info"
	}
	if typ == "" {
		typ = "info"
	}
	payload, _ := json.Marshal(map[string]string{"m": msg, "t": typ})
	enc := base64.RawURLEncoding.EncodeToString(payload)
	sig := s.mac("flash", enc)
	http.SetCookie(w, &http.Cookie{
		Name:     flashCookie,
		Value:    enc + "." + sig,
		Path:     "/admin",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   60,
	})
}

func (s *Server) popFlash(w http.ResponseWriter, r *http.Request) (string, string) {
	c, err := r.Cookie(flashCookie)
	if err != nil {
		return "", ""
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: "", Path: "/admin", HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode, MaxAge: -1})
	enc, sig, ok := strings.Cut(c.Value, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(s.mac("flash", enc))) {
		return "", ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return "", ""
	}
	var v struct {
		M string `json:"m"`
		T string `json:"t"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return "", ""
	}
	return v.M, v.T
}

func (s *Server) adminBase(r *http.Request, active string, w http.ResponseWriter) render.AdminBase {
	msg, typ := s.popFlash(w, r)
	return render.AdminBase{
		Site:      s.renderer.Site(s.cfg),
		AdminUser: s.cfg.AdminUser,
		CSRF:      s.currentCSRF(r),
		Flash:     msg,
		FlashType: typ,
		Active:    active,
		LoggedIn:  true,
	}
}

func constTimeEqual(a, b string) bool {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}
