// Package auth implements FR-34 identity: OpenID Connect sign-in (authorization
// code + PKCE, RS256 ID-token verification against the IdP's JWKS), HMAC-signed
// session cookies, and step-up MFA detection from the `amr` claim. AUTH_MODE=local
// signs users in with an email and password (password.go); AUTH_MODE=demo keeps
// the persona switcher for local demos.
package auth

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Mode         string // demo | local | oidc
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string // e.g. https://app.example.com/api/auth/callback
	Secret       []byte
	RequireMFA   bool
	AutoRole     string // provision unknown users with this role ("" = deny)
	SessionTTL   time.Duration
	HTTP         *http.Client
	SecureCookie bool     // set the Secure flag on session cookies (HTTPS deployments)
	Limiter      *Limiter // failed sign-in lockout for AUTH_MODE=local

	mu   sync.Mutex
	disc *discovery
	keys map[string]*rsa.PublicKey
}

type discovery struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	Issuer                string `json:"issuer"`
}

func FromEnv() *Config {
	c := &Config{Mode: strings.ToLower(os.Getenv("AUTH_MODE")), Issuer: strings.TrimRight(os.Getenv("OIDC_ISSUER"), "/"), ClientID: os.Getenv("OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"), RedirectURL: os.Getenv("OIDC_REDIRECT_URL"), RequireMFA: os.Getenv("OIDC_REQUIRE_MFA") == "true",
		AutoRole: os.Getenv("OIDC_AUTO_PROVISION_ROLE"), SessionTTL: 8 * time.Hour, HTTP: &http.Client{Timeout: 15 * time.Second}}
	if c.Mode != "oidc" && c.Mode != "local" {
		c.Mode = "demo"
	}
	c.SecureCookie = strings.HasPrefix(c.RedirectURL, "https") || strings.HasPrefix(os.Getenv("PUBLIC_APP_URL"), "https")
	c.Limiter = NewLimiter()
	c.Secret = []byte(os.Getenv("SESSION_SECRET"))
	if len(c.Secret) < 32 {
		c.Secret = make([]byte, 32)
		_, _ = rand.Read(c.Secret)
	}
	return c
}

// ---------- signed values ----------

func (c *Config) sign(payload []byte) string {
	m := hmac.New(sha256.New, c.Secret)
	m.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + hex.EncodeToString(m.Sum(nil))
}

func (c *Config) verify(v string) ([]byte, bool) {
	i := strings.LastIndex(v, ".")
	if i < 0 {
		return nil, false
	}
	p, err := base64.RawURLEncoding.DecodeString(v[:i])
	if err != nil {
		return nil, false
	}
	m := hmac.New(sha256.New, c.Secret)
	m.Write(p)
	want := hex.EncodeToString(m.Sum(nil))
	return p, hmac.Equal([]byte(want), []byte(v[i+1:]))
}

type Session struct {
	UserID string   `json:"uid"`
	Exp    int64    `json:"exp"`
	AMR    []string `json:"amr"`
}

func (s Session) MFA() bool {
	for _, a := range s.AMR {
		switch strings.ToLower(a) {
		case "mfa", "otp", "hwk", "swk", "fido", "sms", "totp":
			return true
		}
	}
	return false
}

const cookieName = "accreta_session"

// SessionMode reports whether identity comes from a signed session cookie.
func (c *Config) SessionMode() bool { return c.Mode == "oidc" || c.Mode == "local" }

func (c *Config) IssueSession(w http.ResponseWriter, s Session) {
	s.Exp = time.Now().Add(c.SessionTTL).Unix()
	b, _ := json.Marshal(s)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: c.sign(b), Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: c.SecureCookie, MaxAge: int(c.SessionTTL.Seconds())})
}

func (c *Config) SessionFrom(r *http.Request) (Session, bool) {
	ck, err := r.Cookie(cookieName)
	if err != nil {
		return Session{}, false
	}
	p, ok := c.verify(ck.Value)
	if !ok {
		return Session{}, false
	}
	var s Session
	if json.Unmarshal(p, &s) != nil || time.Now().Unix() > s.Exp {
		return Session{}, false
	}
	return s, true
}

func ClearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
}

// ---------- OIDC ----------

func (c *Config) discover() (*discovery, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disc != nil {
		return c.disc, nil
	}
	resp, err := c.HTTP.Get(c.Issuer + "/.well-known/openid-configuration")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var d discovery
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil || d.TokenEndpoint == "" {
		return nil, errors.New("invalid OIDC discovery document")
	}
	c.disc = &d
	return c.disc, nil
}

func randStr(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// LoginURL starts the authorization-code + PKCE flow; the state cookie binds the callback.
func (c *Config) Login(w http.ResponseWriter, r *http.Request) {
	d, err := c.discover()
	if err != nil {
		http.Error(w, "identity provider unavailable: "+err.Error(), http.StatusBadGateway)
		return
	}
	state, nonce, verifier := randStr(16), randStr(16), randStr(32)
	b, _ := json.Marshal(map[string]any{"s": state, "n": nonce, "v": verifier, "e": time.Now().Add(10 * time.Minute).Unix()})
	http.SetCookie(w, &http.Cookie{Name: "accreta_oidc", Value: c.sign(b), Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	ch := sha256.Sum256([]byte(verifier))
	q := url.Values{"response_type": {"code"}, "client_id": {c.ClientID}, "redirect_uri": {c.RedirectURL}, "scope": {"openid email profile"},
		"state": {state}, "nonce": {nonce}, "code_challenge": {base64.RawURLEncoding.EncodeToString(ch[:])}, "code_challenge_method": {"S256"}}
	http.Redirect(w, r, d.AuthorizationEndpoint+"?"+q.Encode(), http.StatusFound)
}

type Identity struct {
	Subject, Email, Name string
	AMR                  []string
}

// Callback exchanges the code and verifies the ID token.
func (c *Config) Callback(r *http.Request) (*Identity, error) {
	ck, err := r.Cookie("accreta_oidc")
	if err != nil {
		return nil, errors.New("sign-in session expired — start again")
	}
	p, ok := c.verify(ck.Value)
	if !ok {
		return nil, errors.New("invalid sign-in state")
	}
	var st struct {
		S, N, V string
		E       int64
	}
	_ = json.Unmarshal(p, &st)
	if st.S != r.URL.Query().Get("state") || time.Now().Unix() > st.E {
		return nil, errors.New("state mismatch")
	}
	if e := r.URL.Query().Get("error"); e != "" {
		return nil, fmt.Errorf("identity provider: %s", e)
	}
	d, err := c.discover()
	if err != nil {
		return nil, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {r.URL.Query().Get("code")}, "redirect_uri": {c.RedirectURL}, "client_id": {c.ClientID}, "code_verifier": {st.V}}
	if c.ClientSecret != "" {
		form.Set("client_secret", c.ClientSecret)
	}
	resp, err := c.HTTP.PostForm(d.TokenEndpoint, form)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var tok struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil || tok.IDToken == "" {
		return nil, fmt.Errorf("token exchange failed %s", tok.Error)
	}
	claims, err := c.VerifyIDToken(tok.IDToken)
	if err != nil {
		return nil, err
	}
	if claims["nonce"] != st.N {
		return nil, errors.New("nonce mismatch")
	}
	id := &Identity{Subject: str(claims["sub"]), Email: strings.ToLower(str(claims["email"])), Name: str(claims["name"])}
	if a, ok := claims["amr"].([]any); ok {
		for _, x := range a {
			id.AMR = append(id.AMR, str(x))
		}
	}
	if id.Email == "" {
		return nil, errors.New("ID token has no email claim")
	}
	return id, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func (c *Config) jwk(kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	if k := c.keys[kid]; k != nil {
		c.mu.Unlock()
		return k, nil
	}
	c.mu.Unlock()
	d, err := c.discover()
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Get(d.JWKSURI)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var set struct {
		Keys []struct{ Kid, Kty, N, E string } `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&set); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keys = map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" {
			continue
		}
		nb, err1 := base64.RawURLEncoding.DecodeString(k.N)
		eb, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil {
			continue
		}
		c.keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(new(big.Int).SetBytes(eb).Int64())}
	}
	if k := c.keys[kid]; k != nil {
		return k, nil
	}
	return nil, errors.New("signing key not found in JWKS")
}

// VerifyIDToken checks the RS256 signature, issuer, audience and expiry.
func (c *Config) VerifyIDToken(tok string) (map[string]any, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed ID token")
	}
	hb, _ := base64.RawURLEncoding.DecodeString(parts[0])
	var hdr struct{ Alg, Kid string }
	_ = json.Unmarshal(hb, &hdr)
	if hdr.Alg != "RS256" {
		return nil, errors.New("unsupported ID token algorithm " + hdr.Alg)
	}
	key, err := c.jwk(hdr.Kid)
	if err != nil {
		return nil, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, h[:], sig); err != nil {
		return nil, errors.New("ID token signature invalid")
	}
	pb, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	if err := json.Unmarshal(pb, &claims); err != nil {
		return nil, err
	}
	if str(claims["iss"]) != c.Issuer {
		return nil, errors.New("ID token issuer mismatch")
	}
	audOK := false
	switch a := claims["aud"].(type) {
	case string:
		audOK = a == c.ClientID
	case []any:
		for _, x := range a {
			audOK = audOK || str(x) == c.ClientID
		}
	}
	if !audOK {
		return nil, errors.New("ID token audience mismatch")
	}
	if exp, ok := claims["exp"].(float64); !ok || time.Now().Unix() > int64(exp) {
		return nil, errors.New("ID token expired")
	}
	return claims, nil
}
