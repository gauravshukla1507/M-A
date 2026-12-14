package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/zensar/accreta/internal/auth"
	"github.com/zensar/accreta/internal/store"
)

const seedPW = "Test-password-2026"

func localEnv(t *testing.T) *env {
	t.Helper()
	t.Setenv("ACCRETA_SEED_PASSWORD", seedPW)
	v := newEnv(t, "local")
	v.api.EnsureLocalPasswords()
	return v
}

// client keeps cookies like a browser and never sends X-User-Id unless asked.
type client struct {
	v *env
	c *http.Client
}

func (v *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{v: v, c: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, hdr map[string]string) (int, map[string]any) {
	c.v.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.v.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	for k, x := range hdr {
		req.Header.Set(k, x)
	}
	resp, err := c.c.Do(req)
	if err != nil {
		c.v.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestLocalSignInFlow(t *testing.T) {
	v := localEnv(t)
	c := v.client()

	if code, _ := c.do("GET", "/api/me", nil, nil); code != 401 {
		t.Fatalf("anonymous /me = %d, want 401", code)
	}
	// The demo header must not grant identity in local mode.
	if code, _ := c.do("GET", "/api/me", nil, map[string]string{"X-User-Id": "u-adm"}); code != 401 {
		t.Fatalf("/me with X-User-Id in local mode = %d, want 401", code)
	}
	if code, out := c.do("GET", "/api/auth/mode", nil, nil); code != 200 || out["mode"] != "local" {
		t.Fatalf("auth mode = %d %v", code, out)
	}
	if code, _ := c.do("POST", "/api/auth/local", map[string]string{"email": "priya.raman@helix.example", "password": "wrong-password-1"}, nil); code != 401 {
		t.Fatalf("wrong password = %d, want 401", code)
	}
	if code, _ := c.do("POST", "/api/auth/local", map[string]string{"email": "nobody@helix.example", "password": seedPW}, nil); code != 401 {
		t.Fatalf("unknown user = %d, want 401", code)
	}
	if code, out := c.do("POST", "/api/auth/local", map[string]string{"email": "Priya.Raman@helix.example", "password": seedPW}, nil); code != 200 {
		t.Fatalf("sign in = %d %v", code, out)
	}
	code, me := c.do("GET", "/api/me", nil, nil)
	if code != 200 || me["id"] != "u-dl" {
		t.Fatalf("/me after sign in = %d %v", code, me)
	}
	if _, ok := me["credentials"]; ok {
		t.Fatal("/me leaked credentials")
	}
	// A header naming someone else is ignored once signed in.
	if _, me2 := c.do("GET", "/api/me", nil, map[string]string{"X-User-Id": "u-adm"}); me2["id"] != "u-dl" {
		t.Fatalf("header overrode session: %v", me2)
	}
	if code, _ := c.do("POST", "/api/auth/logout", map[string]string{}, nil); code != 200 {
		t.Fatalf("logout = %d", code)
	}
	if code, _ := c.do("GET", "/api/me", nil, nil); code != 401 {
		t.Fatalf("/me after logout = %d, want 401", code)
	}

	// Audit trail records sign-ins and failures.
	var actions []string
	v.s.Read(func(st *store.State) {
		for _, a := range st.Audit {
			actions = append(actions, a.Action)
		}
	})
	joined := strings.Join(actions, ",")
	for _, want := range []string{"auth.signin_failed", "auth.signin"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("audit missing %s: %s", want, joined)
		}
	}
}

func TestLocalLockout(t *testing.T) {
	v := localEnv(t)
	c := v.client()
	body := map[string]string{"email": "elena.rossi@helix.example", "password": "not-the-password-9"}
	for i := 0; i < 5; i++ {
		if code, _ := c.do("POST", "/api/auth/local", body, nil); code != 401 {
			t.Fatalf("attempt %d = %d, want 401", i+1, code)
		}
	}
	body["password"] = seedPW
	if code, _ := c.do("POST", "/api/auth/local", body, nil); code != 429 {
		t.Fatalf("correct password while locked = %d, want 429", code)
	}
}

func TestLocalPasswordChangeAndAdminReset(t *testing.T) {
	v := localEnv(t)
	priya := v.client()
	priya.do("POST", "/api/auth/local", map[string]string{"email": "priya.raman@helix.example", "password": seedPW}, nil)

	if code, _ := priya.do("POST", "/api/auth/password", map[string]string{"current": "wrong", "new": "Another-password-1"}, nil); code != 403 {
		t.Fatalf("change with wrong current = %d, want 403", code)
	}
	if code, _ := priya.do("POST", "/api/auth/password", map[string]string{"current": seedPW, "new": "short1"}, nil); code != 400 {
		t.Fatalf("weak password = %d, want 400", code)
	}
	if code, out := priya.do("POST", "/api/auth/password", map[string]string{"current": seedPW, "new": "Another-password-1"}, nil); code != 200 {
		t.Fatalf("change = %d %v", code, out)
	}
	fresh := v.client()
	if code, _ := fresh.do("POST", "/api/auth/local", map[string]string{"email": "priya.raman@helix.example", "password": seedPW}, nil); code != 401 {
		t.Fatalf("old password still works: %d", code)
	}
	if code, _ := fresh.do("POST", "/api/auth/local", map[string]string{"email": "priya.raman@helix.example", "password": "Another-password-1"}, nil); code != 200 {
		t.Fatalf("new password rejected: %d", code)
	}

	// Only the tenant admin may reset someone else's password.
	if code, _ := priya.do("POST", "/api/admin/users/u-cfo/password", map[string]string{"password": "Reset-password-22"}, nil); code != 403 {
		t.Fatalf("deal lead reset = %d, want 403", code)
	}
	adm := v.client()
	adm.do("POST", "/api/auth/local", map[string]string{"email": "sam.patel@helix.example", "password": seedPW}, nil)
	if code, out := adm.do("POST", "/api/admin/users/u-cfo/password", map[string]string{"password": "Reset-password-22"}, nil); code != 200 {
		t.Fatalf("admin reset = %d %v", code, out)
	}
	elena := v.client()
	if code, _ := elena.do("POST", "/api/auth/local", map[string]string{"email": "elena.rossi@helix.example", "password": "Reset-password-22"}, nil); code != 200 {
		t.Fatalf("sign in with reset password = %d", code)
	}
}

func TestLocalEndpointsOffInDemoMode(t *testing.T) {
	v := newEnv(t, "demo")
	c := v.client()
	if code, _ := c.do("POST", "/api/auth/local", map[string]string{"email": "priya.raman@helix.example", "password": seedPW}, nil); code != 404 {
		t.Fatalf("local sign-in in demo mode = %d, want 404", code)
	}
}

func TestPasswordHashing(t *testing.T) {
	h, err := auth.HashPassword("Correct-horse-9")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "pbkdf2-sha256$600000$") {
		t.Fatalf("unexpected hash format %q", h)
	}
	if !auth.CheckPassword(h, "Correct-horse-9") || auth.CheckPassword(h, "correct-horse-9") || auth.CheckPassword("", "x") {
		t.Fatal("password check wrong")
	}
	h2, _ := auth.HashPassword("Correct-horse-9")
	if h == h2 {
		t.Fatal("hash is not salted")
	}
}
