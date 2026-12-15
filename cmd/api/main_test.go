package main

import (
	"crypto/rand"
	"crypto/rsa"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hilmi-raif/whatsapp-reminder/internal/handler"
	"github.com/hilmi-raif/whatsapp-reminder/internal/store"
	"github.com/hilmi-raif/whatsapp-reminder/web"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

func TestLoadAuthConfigAndVersion(t *testing.T) {
	t.Setenv("ADMIN_USERNAME", "")
	t.Setenv("ADMIN_PASSWORD_HASH", "")
	t.Setenv("JWT_SECRET", "")

	if _, _, _, err := loadAuthConfig(false); err == nil {
		t.Fatal("expected error when ADMIN_USERNAME missing")
	}
	t.Setenv("ADMIN_USERNAME", "admin")
	if _, _, _, err := loadAuthConfig(false); err == nil {
		t.Fatal("expected error when ADMIN_PASSWORD_HASH missing")
	}
	t.Setenv("ADMIN_PASSWORD_HASH", "hash")
	if _, _, _, err := loadAuthConfig(false); err == nil {
		t.Fatal("expected error when JWT_SECRET missing")
	}

	t.Setenv("ADMIN_USERNAME", "")
	t.Setenv("ADMIN_PASSWORD_HASH", "")
	t.Setenv("JWT_SECRET", "")
	user, hash, secret, err := loadAuthConfig(true)
	if err != nil || user != "admin" || hash == "" || len(secret) != 32 {
		t.Fatalf("unexpected insecure default config: user=%q len=%d err=%v", user, len(secret), err)
	}

	t.Setenv("ADMIN_USERNAME", "root")
	t.Setenv("ADMIN_PASSWORD_HASH", "$2a$10$hash")
	t.Setenv("JWT_SECRET", "short")
	user, hash, secret, err = loadAuthConfig(false)
	if err != nil || user != "root" || hash != "$2a$10$hash" || string(secret) != "short" {
		t.Fatalf("unexpected explicit config: user=%q err=%v", user, err)
	}

	origVersion := Version
	Version = "v1.2.3"
	if got := getVersion(); got != "v1.2.3" {
		t.Fatalf("expected v1.2.3, got %q", got)
	}
	Version = "dev"
	_ = getVersion()
	Version = origVersion
}

func TestPublicIndexShowsBuildVersion(t *testing.T) {
	previous := Version
	t.Cleanup(func() { Version = previous })
	staticFS, err := fs.Sub(web.StaticAssets, "static")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ version, label string }{
		{"dev", "vdev"},
		{"1.2.3", "v1.2.3"},
		{"v1.2.3", "v1.2.3"},
		{"dev<&", "vdev&lt;&amp;"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			Version = tc.version
			router := buildRouter("admin", "", nil, &handler.APIHandler{}, staticFS)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
			want := `class="app-version-badge">` + tc.label + `</span>`
			if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), want) {
				t.Fatalf("public index status %d, missing %s", res.Code, want)
			}
		})
	}
}

func TestPublicIndexRejectsInvalidTemplate(t *testing.T) {
	staticFS := fstest.MapFS{"index.html": {Data: []byte(`{{ .Version`)}}
	router := buildRouter("admin", "", nil, &handler.APIHandler{}, staticFS)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
	if res.Code != http.StatusInternalServerError || strings.Contains(res.Body.String(), "{{ .Version") {
		t.Fatalf("expected a generic 500 for the invalid template, got %d: %s", res.Code, res.Body.String())
	}
}

func TestRouterAuthMiddlewareSecurityHeadersAndStatic(t *testing.T) {
	origSecret := jwtSecret
	origProxy := trustProxyHeaders
	defer func() {
		jwtSecret = origSecret
		trustProxyHeaders = origProxy
	}()
	jwtSecret = []byte("01234567890123456789012345678901")
	trustProxyHeaders = true

	db, err := store.NewSQLiteStore(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer func() { _ = db.Close() }()

	passHashBytes, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.MinCost)
	limiter := newLoginLimiter(2, time.Minute)
	staticFS, err := fs.Sub(web.StaticAssets, "static")
	if err != nil {
		t.Fatalf("sub fs: %v", err)
	}
	router := buildRouter("admin", string(passHashBytes), limiter, &handler.APIHandler{Store: db}, staticFS)

	rrStatic := httptest.NewRecorder()
	router.ServeHTTP(rrStatic, httptest.NewRequest(http.MethodGet, "/", nil))
	if rrStatic.Code != http.StatusOK || rrStatic.Header().Get("X-Frame-Options") != "DENY" || rrStatic.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("unexpected static response: code=%d headers=%v", rrStatic.Code, rrStatic.Header())
	}

	reqCross := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	reqCross.Host = "localhost:8090"
	reqCross.Header.Set("Origin", "https://evil.example")
	rrCross := httptest.NewRecorder()
	router.ServeHTTP(rrCross, reqCross)
	if rrCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-origin, got %d", rrCross.Code)
	}

	rrUnauth := httptest.NewRecorder()
	router.ServeHTTP(rrUnauth, httptest.NewRequest(http.MethodGet, "/api/session", nil))
	if rrUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 session check, got %d", rrUnauth.Code)
	}
	rrProtected := httptest.NewRecorder()
	router.ServeHTTP(rrProtected, httptest.NewRequest(http.MethodGet, "/api/reminders", nil))
	if rrProtected.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 protected route, got %d", rrProtected.Code)
	}

	for _, body := range []string{`{bad`, `{"username":"admin","password":""}`, `{"username":"admin","password":"wrong"}`} {
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(body))
		req.RemoteAddr = "10.0.0.1:1234"
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
	}
	req429 := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"admin","password":"wrong"}`))
	req429.RemoteAddr = "10.0.0.1:1234"
	rr429 := httptest.NewRecorder()
	router.ServeHTTP(rr429, req429)
	if rr429.Code != http.StatusTooManyRequests || rr429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d", rr429.Code)
	}

	t.Setenv("JWT_EXP_HOURS", "24")
	reqOK := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"admin","password":"pass123","rememberMe":true}`))
	reqOK.Host = "localhost:8090"
	reqOK.Header.Set("Origin", "https://localhost:8090")
	reqOK.Header.Set("X-Forwarded-Proto", "https, http")
	reqOK.Header.Set("X-Forwarded-For", "192.168.1.5, 10.0.0.1")
	rrOK := httptest.NewRecorder()
	router.ServeHTTP(rrOK, reqOK)
	if rrOK.Code != http.StatusOK || len(rrOK.Result().Cookies()) == 0 {
		t.Fatalf("expected 200 and session cookie, got %d body=%s", rrOK.Code, rrOK.Body.String())
	}
	tokenCookie := rrOK.Result().Cookies()[0]
	if !tokenCookie.Secure || tokenCookie.MaxAge != 24*3600 {
		t.Fatalf("unexpected token cookie attributes: %+v", tokenCookie)
	}

	reqSess := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	reqSess.AddCookie(tokenCookie)
	rrSess := httptest.NewRecorder()
	router.ServeHTTP(rrSess, reqSess)
	if rrSess.Code != http.StatusOK || !strings.Contains(rrSess.Body.String(), `"status":"ok"`) {
		t.Fatalf("expected 200 session check, got %d (%s)", rrSess.Code, rrSess.Body.String())
	}

	reqList := httptest.NewRequest(http.MethodGet, "/api/reminders", nil)
	reqList.AddCookie(tokenCookie)
	rrList := httptest.NewRecorder()
	router.ServeHTTP(rrList, reqList)
	if rrList.Code != http.StatusOK {
		t.Fatalf("expected 200 authenticated list, got %d", rrList.Code)
	}

	rrOut := httptest.NewRecorder()
	router.ServeHTTP(rrOut, httptest.NewRequest(http.MethodPost, "/api/logout", nil))
	if rrOut.Code != http.StatusNoContent {
		t.Fatalf("expected 204 logout, got %d", rrOut.Code)
	}
}

func TestMainHelpersLimiterAndJWTRejection(t *testing.T) {
	origSecret := jwtSecret
	origProxy := trustProxyHeaders
	defer func() {
		jwtSecret = origSecret
		trustProxyHeaders = origProxy
	}()
	jwtSecret = []byte("secret-key-for-tests-32-bytes-ok")
	trustProxyHeaders = true

	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	badTok, _ := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"sub": "admin"}).SignedString(rsaKey)
	if validateJWT(badTok) {
		t.Fatal("expected RS256 token to fail HMAC validation")
	}

	tooLarge := strings.Repeat("a", (1<<20)+10)
	rrLarge := httptest.NewRecorder()
	if handler.DecodeJSONBody(rrLarge, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"x":"`+tooLarge+`"}`)), &map[string]string{}) {
		t.Fatal("expected oversized JSON body to fail")
	}
	if rrLarge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rrLarge.Code)
	}
	rrTrail := httptest.NewRecorder()
	if handler.DecodeJSONBody(rrTrail, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}{}`)), &struct{}{}) {
		t.Fatal("expected trailing JSON data to fail")
	}

	if parseSlogLevel("DEBUG") != slog.LevelDebug ||
		parseSlogLevel("WARN") != slog.LevelWarn ||
		parseSlogLevel("ERROR") != slog.LevelError ||
		parseSlogLevel("") != slog.LevelInfo {
		t.Fatal("unexpected parseSlogLevel output")
	}
	t.Setenv("LOG_LEVEL", "WARN")
	initLogger()

	t.Setenv("LOGIN_MAX_TRACKED_IPS", "2")
	t.Setenv("LOGIN_TRACK_TTL_SECONDS", "10")
	t.Setenv("LOGIN_TRACK_CLEANUP_SECONDS", "1")
	lim := newLoginLimiter(3, time.Minute)
	now := time.Now()
	lim.RecordFailure("ip1", now)
	lim.RecordFailure("ip2", now.Add(time.Millisecond))
	lim.RecordFailure("ip3", now.Add(2*time.Millisecond))
	if len(lim.states) > 2 {
		t.Fatalf("expected max 2 tracked IPs, got %d", len(lim.states))
	}
	lim.Allow("ip2", now.Add(20*time.Second))
	lim.RecordSuccess("ip2")

	disabledLim := newLoginLimiter(0, time.Minute)
	if ok, _ := disabledLim.Allow("ip", now); !ok || disabledLim.RecordFailure("ip", now) != 0 {
		t.Fatal("expected disabled limiter to allow all")
	}
	disabledLim.RecordSuccess("ip")

	reqRealIP := httptest.NewRequest(http.MethodGet, "/", nil)
	reqRealIP.Header.Set("X-Real-IP", "203.0.113.5")
	if got := loginLimiterKey(reqRealIP); got != "203.0.113.5" {
		t.Fatalf("expected X-Real-IP, got %q", got)
	}
	reqUnknown := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUnknown.RemoteAddr = ""
	if got := loginLimiterKey(reqUnknown); got != "unknown" {
		t.Fatalf("expected unknown addr, got %q", got)
	}
	if trustedClientIPFromForwardedFor("bad-ip") != "" || trustedClientIPFromForwardedFor("") != "" {
		t.Fatal("expected invalid XFF to return empty")
	}
	if normalizeHostPort("", "http") != "" || normalizeHostPort("localhost", "https") != "localhost:443" {
		t.Fatal("unexpected normalizeHostPort output")
	}
	if nonNegativeIntFromEnv("MISSING_ENV", 7) != 7 {
		t.Fatal("expected env fallback")
	}
	t.Setenv("BAD_INT_ENV", "-5")
	if nonNegativeIntFromEnv("BAD_INT_ENV", 7) != 7 {
		t.Fatal("expected negative env fallback")
	}
	if ceilSeconds(0) != 1 || ceilSeconds(1500*time.Millisecond) != 2 {
		t.Fatal("unexpected ceilSeconds output")
	}

	r := chi.NewRouter()
	FileServer(r, "/assets", http.Dir(t.TempDir()))
	rrRedir := httptest.NewRecorder()
	r.ServeHTTP(rrRedir, httptest.NewRequest(http.MethodGet, "/assets", nil))
	if rrRedir.Code != http.StatusMovedPermanently {
		t.Fatalf("expected 301 redirect for /assets, got %d", rrRedir.Code)
	}
}
