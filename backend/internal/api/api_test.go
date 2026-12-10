package api

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/auth"
	"github.com/zensar/accreta/internal/connectors"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/export"
	"github.com/zensar/accreta/internal/ingest"
	"github.com/zensar/accreta/internal/seed"
	"github.com/zensar/accreta/internal/store"
)

type env struct {
	t   *testing.T
	srv *httptest.Server
	s   *store.Store
	e   *agents.Engine
	api *Server
}

func newEnv(t *testing.T, mode string) *env {
	t.Helper()
	s := store.New("")
	e := agents.New(s, nil, 0)
	seed.Load(s, e)
	a := auth.FromEnv()
	a.Mode = mode
	api := &Server{S: s, E: e, Auth: a, Conn: connectors.New(e)}
	srv := httptest.NewServer(api.Routes())
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, s: s, e: e, api: api}
}

func (v *env) do(method, path, user string, body any) (int, map[string]any, []byte) {
	v.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, v.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.Header.Set("X-User-Id", user)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		v.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, raw
}

func (v *env) gate(dealID, kind string) string {
	var id string
	v.s.Read(func(st *store.State) {
		for _, g := range st.Gates {
			if g.DealID == dealID && g.Kind == kind && g.Status == "pending" {
				id = g.ID
			}
		}
	})
	return id
}

func (v *env) runOrion() {
	v.t.Helper()
	if err := v.e.Decide(v.gate("orion", "plan"), "u-dl", "approved", ""); err != nil {
		v.t.Fatal(err)
	}
	if err := v.e.Start("orion", "u-tdl"); err != nil {
		v.t.Fatal(err)
	}
	if _, err := v.e.ChooseScenario("orion", "u-cfo", "coexist_consolidate"); err != nil {
		v.t.Fatal(err)
	}
}

func TestExportsAreGatedWithFourEyes(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	code, g, _ := v.do("POST", "/api/deals/orion/exports", "u-dl", map[string]string{"kind": "blueprint_xlsx"})
	if code != 201 {
		t.Fatalf("request export: %d %v", code, g)
	}
	xid := g["id"].(string)
	if code, _, _ := v.do("GET", "/api/exports/"+xid+"/download", "u-dl", nil); code != 409 {
		t.Fatalf("download before approval should be refused, got %d", code)
	}
	gid := g["gateId"].(string)
	if code, m, _ := v.do("POST", "/api/gates/"+gid+"/decide", "u-dl", map[string]string{"decision": "approved"}); code != 403 || !strings.Contains(fmt.Sprint(m["error"]), "four-eyes") {
		t.Fatalf("requester must not approve own export: %d %v", code, m)
	}
	if code, _, _ := v.do("POST", "/api/gates/"+gid+"/decide", "u-cfo", map[string]string{"decision": "approved"}); code != 200 {
		t.Fatalf("CFO approval failed: %d", code)
	}
	code, _, raw := v.do("GET", "/api/exports/"+xid+"/download", "u-dl", nil)
	if code != 200 || !bytes.HasPrefix(raw, []byte("PK")) {
		t.Fatalf("expected an xlsx zip, got %d", code)
	}
	// round-trip the workbook through our own Excel reader
	csvText := ingest.Extract("bp.xlsx", raw)[0].Text
	if !strings.Contains(csvText, "Identity federation") {
		t.Fatalf("xlsx content missing: %s", csvText[:min(200, len(csvText))])
	}
	// old ungated endpoint is gone
	if code, _, _ := v.do("GET", "/api/deals/orion/blueprint/export.csv", "u-dl", nil); code == 200 {
		t.Fatal("ungated CSV export must not exist")
	}
}

func TestHRSensitiveFindingsAreRedacted(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	_, _, raw := v.do("GET", "/api/deals/orion/findings", "u-tdl", nil)
	var fs []domain.Finding
	_ = json.Unmarshal(raw, &fs)
	var kp *domain.Finding
	for i := range fs {
		if fs[i].Label == "hr_sensitive" {
			kp = &fs[i]
		}
	}
	if kp == nil || !kp.Redacted || strings.Contains(kp.Title, "Billing") || len(kp.Evidence) != 0 {
		t.Fatalf("diligence lead without clearance should see a redacted stub, got %+v", kp)
	}
	_, _, raw = v.do("GET", "/api/deals/orion/findings", "u-dl", nil)
	fs = nil
	_ = json.Unmarshal(raw, &fs)
	for _, f := range fs {
		if f.Label == "hr_sensitive" && (f.Redacted || !strings.Contains(f.Title, "Key-person")) {
			t.Fatal("deal lead with HR clearance should see the full finding")
		}
	}
}

func TestAtlasScenario2And4(t *testing.T) {
	v := newEnv(t, "demo")
	if code, _, _ := v.do("POST", "/api/deals/atlas/plan", "u-dl", nil); code != 200 {
		t.Fatalf("plan: %d", code)
	}
	if err := v.e.Decide(v.gate("atlas", "plan"), "u-dl", "approved", ""); err != nil {
		t.Fatal(err)
	}
	_ = v.e.Start("atlas", "u-dl")
	var titles []string
	var interview, flows int
	var fit float64
	v.s.Read(func(st *store.State) {
		d := st.Deal("atlas")
		for _, f := range d.Findings {
			titles = append(titles, f.Title)
		}
		interview, flows = len(d.Interview), len(d.DataFlows)
		if d.OutsideIn != nil {
			fit = d.OutsideIn.FitScore
		}
	})
	joined := strings.Join(titles, " | ")
	for _, want := range []string{"Personal data in Atlas Service Desk held in INDIA", "code-scan issues in Atlas Service Desk", "dependency vulnerabilities on internet-facing Atlas Delivery Portal", "Low delivery maturity"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
	if interview < 3 || flows < 3 || fit == 0 {
		t.Errorf("interview=%d flows=%d fit=%.2f", interview, flows, fit)
	}
}

func TestOfficeAndCloudIngestion(t *testing.T) {
	docx := export.DOCX([]export.Para{{Text: "Architecture", Heading: 1}, {Text: "System: Orion Payments | Capability: Payments | Tech: PHP 5.6 | Criticality: high"}})
	if got := ingest.Extract("arch.docx", docx)[0]; got.Status != "" || !strings.Contains(got.Text, "System: Orion Payments") {
		t.Fatalf("docx extraction failed: %+v", got)
	}
	if got := ingest.Extract("scan.png", []byte{0x89, 'P', 'N', 'G'})[0]; got.Status != "failed" || !strings.Contains(got.Reason, "OCR") {
		t.Fatalf("image should be flagged for OCR: %+v", got)
	}
	pdf := []byte("%PDF-1.4\n1 0 obj << /Length 44 >> stream\nBT /F1 12 Tf (Single multi-tenant platform) Tj ET\nendstream endobj\n%%EOF")
	if got := ingest.Extract("cim.pdf", pdf)[0]; !strings.Contains(got.Text, "[p.1] Single multi-tenant platform") {
		t.Fatalf("pdf extraction failed: %+v", got)
	}
	aws := `{"configurationItems":[{"resourceId":"db-1","resourceType":"AWS::RDS::DBInstance","awsRegion":"ap-south-1","tags":{"system":"Billing","pii":"true"},"configuration":{"publiclyAccessible":false,"storageEncrypted":false}}]}`
	got := ingest.Extract("config.json", []byte(aws))[0]
	if !strings.HasSuffix(got.Name, ".csv") || !strings.Contains(got.Text, "db-1,AWS::RDS::DBInstance,ap-south-1,Billing,false,false,true,true") {
		t.Fatalf("AWS Config not normalised: %+v", got)
	}
	if ingest.Classify(got.Name, got.Text) != "cloud_inventory" {
		t.Fatal("normalised inventory should classify as cloud_inventory")
	}
	tf := `{"terraform_version":"1.7.0","resources":[{"type":"aws_s3_bucket","name":"x","instances":[{"attributes":{"id":"bucket-1","region":"eu-west-1","tags":{"system":"Lake"}}}]}]}`
	if got := ingest.Extract("terraform.tfstate", []byte(tf))[0]; !strings.Contains(got.Text, "bucket-1,aws_s3_bucket,eu-west-1,Lake") {
		t.Fatalf("terraform state not normalised: %+v", got)
	}
	// upload through the API (multipart, ZIP with two members)
	v := newEnv(t, "demo")
	var zbuf bytes.Buffer
	{
		zw := newZip(&zbuf)
		zw("docs/arch.docx", docx)
		zw("notes.txt", []byte("Integration note: Billing uses a nightly batch."))
	}
	code, out := v.upload("orion", "u-tdl", "bundle.zip", zbuf.Bytes())
	if code != 200 || !strings.Contains(out, "bundle.zip/docs/arch.docx") || !strings.Contains(out, "bundle.zip/notes.txt") {
		t.Fatalf("zip upload: %d %s", code, out)
	}
}

func (v *env) upload(deal, user, name string, b []byte) (int, string) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("files", name)
	_, _ = fw.Write(b)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", v.srv.URL+"/api/deals/"+deal+"/evidence", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-User-Id", user)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		v.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func TestReplanOnNewEvidenceNeedsApproval(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	_, err := v.e.AddEvidence("orion", "u-tdl", "late-sbom.cdx.json", `{"bomFormat":"CycloneDX","components":[{"bom-ref":"x","name":"gpl-thing","version":"1","licenses":[{"license":{"id":"GPL-3.0-only"}}],"properties":[{"name":"accreta:system","value":"Orion Mobile SDK"}]}]}`, "vdr", "target", "")
	if err != nil {
		t.Fatal(err)
	}
	gid := v.gate("orion", "plan_change")
	if gid == "" {
		t.Fatal("expected a plan-change gate for re-running tasks on new SBOM evidence")
	}
	if err := v.e.Decide(gid, "u-dl", "approved", ""); err != nil {
		t.Fatal(err)
	}
	found := false
	v.s.Read(func(st *store.State) {
		for _, f := range st.Deal("orion").Findings {
			if strings.Contains(f.Title, "gpl-thing") {
				found = true
			}
		}
	})
	if !found {
		t.Fatal("re-run should have produced a finding for the new component")
	}
}

func TestNotificationsAndSLA(t *testing.T) {
	v := newEnv(t, "demo")
	n := agents.NewNotifier(v.e)
	n.Tick(time.Now())
	_, m, _ := v.do("GET", "/api/notifications", "u-dl", nil)
	if m["unread"].(float64) < 1 {
		t.Fatalf("deal lead should have a plan-approval notification: %v", m)
	}
	n.Tick(time.Now().Add(48 * time.Hour))
	_, m, _ = v.do("GET", "/api/notifications", "u-dl", nil)
	sla := false
	for _, it := range m["items"].([]any) {
		if it.(map[string]any)["kind"] == "sla" {
			sla = true
		}
	}
	if !sla {
		t.Fatal("expected an SLA reminder after the plan gate passed its SLA")
	}
}

func TestTeamBarrierAndSettings(t *testing.T) {
	v := newEnv(t, "demo")
	if code, _, _ := v.do("POST", "/api/deals", "u-adm", map[string]any{"codename": "RIVAL", "target": "Orion Software Inc.", "acquirer": "Rival bidder"}); code != 201 {
		t.Fatalf("create deal: %d", code)
	}
	var members []string
	v.s.Read(func(st *store.State) { members = st.Deal("rival").Deal.Members })
	if len(members) != 1 || members[0] != "u-adm" {
		t.Fatalf("ORION team members must not be auto-added to a competing deal for the same target: %v", members)
	}
	code, m, _ := v.do("POST", "/api/deals/rival/team", "u-adm", map[string]string{"userId": "u-tdl", "action": "add"})
	if code != 409 || !strings.Contains(fmt.Sprint(m["error"]), "information barrier") {
		t.Fatalf("expected an information-barrier block, got %d %v", code, m)
	}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/settings", "u-dl", map[string]any{"budgetUsd": 1200, "baselineDays": 30, "maxRunMinutes": 45}); code != 200 {
		t.Fatalf("settings: %d", code)
	}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/settings", "u-il", map[string]any{"budgetUsd": 1}); code != 403 {
		t.Fatal("integration lead must not change the budget")
	}
}

func TestCryptoShredAndEncryptedSnapshot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "snap.json")
	os.Setenv("ACCRETA_MASTER_KEY", strings.Repeat("ab", 32))
	defer os.Unsetenv("ACCRETA_MASTER_KEY")
	s := store.New(path)
	e := agents.New(s, nil, 0)
	seed.Load(s, e)
	time.Sleep(1200 * time.Millisecond) // let the snapshot loop write
	b, _ := os.ReadFile(path)
	if bytes.Contains(b, []byte("single multi-tenant")) {
		t.Fatal("snapshot must not contain plaintext target data")
	}
	s2 := store.New(path)
	if !s2.Load() {
		t.Fatal("encrypted snapshot should load with the same master key")
	}
	if err := e.CloseDeal("atlas", "u-dl", "abandoned"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Shred("atlas", "u-tdl", "x"); err == nil {
		t.Fatal("only the tenant admin may shred")
	}
	if err := e.SetLegalHold("atlas", "u-adm", true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Shred("atlas", "u-adm", "x"); err == nil {
		t.Fatal("legal hold must block deletion")
	}
	_ = e.SetLegalHold("atlas", "u-adm", false)
	cert, err := e.Shred("atlas", "u-adm", "customer deletion request")
	if err != nil || cert.KeyFingerprint == "" {
		t.Fatalf("shred: %v %+v", err, cert)
	}
	gone := true
	s.Read(func(st *store.State) { gone = st.Deal("atlas") == nil })
	if !gone {
		t.Fatal("deal data should be deleted")
	}
	if _, ok := s.KeyInfo().Keys["atlas"]; ok {
		t.Fatal("deal key should be destroyed")
	}
}

func TestSCIMProvisioning(t *testing.T) {
	os.Setenv("SCIM_TOKEN", "scim-secret")
	defer os.Unsetenv("SCIM_TOKEN")
	v := newEnv(t, "demo")
	req, _ := http.NewRequest("POST", v.srv.URL+"/scim/v2/Users", strings.NewReader(`{"userName":"new.user@helix.example","displayName":"New User","roles":[{"value":"integration_lead"}]}`))
	req.Header.Set("Authorization", "Bearer scim-secret")
	resp, _ := http.DefaultClient.Do(req)
	var u map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&u)
	if resp.StatusCode != 201 || u["active"] != true {
		t.Fatalf("scim create: %d %v", resp.StatusCode, u)
	}
	req, _ = http.NewRequest("PATCH", v.srv.URL+"/scim/v2/Users/u-tdl", strings.NewReader(`{"Operations":[{"op":"replace","path":"active","value":false}]}`))
	req.Header.Set("Authorization", "Bearer scim-secret")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("scim deactivate: %d", resp.StatusCode)
	}
	if code, _, _ := v.do("GET", "/api/deals/orion", "u-tdl", nil); code != 401 && code != 404 {
		t.Fatalf("deactivated user must lose access, got %d", code)
	}
	req, _ = http.NewRequest("GET", v.srv.URL+"/scim/v2/Users", nil)
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 401 {
		t.Fatal("SCIM without a token must be refused")
	}
}

func TestGitHubConnectorReadOnly(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer write-token" {
			w.Header().Set("X-OAuth-Scopes", "repo, read:org")
		}
		switch {
		case r.URL.Path == "/":
			w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/languages"):
			w.Write([]byte(`{"Go":1200,"TypeScript":300}`))
		case strings.HasSuffix(r.URL.Path, "/contributors"):
			w.Write([]byte(`[{"login":"alice","contributions":900},{"login":"bob","contributions":800},{"login":"carol","contributions":50}]`))
		case strings.HasSuffix(r.URL.Path, "/actions/workflows"):
			w.Write([]byte(`{"workflows":[{"name":"deploy-prod","path":".github/workflows/deploy.yml"}]}`))
		default:
			w.Write([]byte(`{"name":"svc"}`))
		}
	}))
	defer gh.Close()
	v := newEnv(t, "demo")
	v.api.Conn.GitHubAPI = gh.URL
	code, m, _ := v.do("POST", "/api/deals/orion/connectors/github", "u-tdl", map[string]any{"repos": []string{"acme/svc"}, "token": "write-token"})
	if code != 409 || !strings.Contains(fmt.Sprint(m["error"]), "write scopes") {
		t.Fatalf("write-scoped token must be rejected before use: %d %v", code, m)
	}
	code, m, _ = v.do("POST", "/api/deals/orion/connectors/github", "u-tdl", map[string]any{"repos": []string{"acme/svc"}, "token": "ro-token", "systemMap": map[string]string{"acme/svc": "Billing Core"}})
	if code != 200 {
		t.Fatalf("github import: %d %v", code, m)
	}
	var raw string
	v.s.Read(func(st *store.State) {
		for _, ev := range st.Deal("orion").Evidence {
			if strings.HasPrefix(ev.Name, "github-metadata") {
				raw = st.Raw[ev.ID]
			}
		}
	})
	if !strings.Contains(raw, `"system": "Billing Core"`) || strings.Contains(raw, "alice") {
		t.Fatalf("metadata should map the system and pseudonymise contributors: %s", raw)
	}
}

func TestVDRFolderSync(t *testing.T) {
	v := newEnv(t, "demo")
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "orion", "7 Technology", "7.3 SBOM"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "orion", "7 Technology", "7.3 SBOM", "notes.md"), []byte("Data room note: SBOM for SDK to follow."), 0o644)
	v.api.Conn.VDRRoot = root
	n, err := v.api.Conn.SyncVDR("orion")
	if err != nil || n != 1 {
		t.Fatalf("sync: %d %v", n, err)
	}
	if n, _ := v.api.Conn.SyncVDR("orion"); n != 0 {
		t.Fatal("second sync must skip duplicates by hash")
	}
	var path string
	v.s.Read(func(st *store.State) {
		for _, ev := range st.Deal("orion").Evidence {
			if ev.Source == "vdr" && strings.HasSuffix(ev.Name, "notes.md") {
				path = ev.Name
			}
		}
	})
	if path != "7 Technology/7.3 SBOM/notes.md" {
		t.Fatalf("VDR folder path should be preserved, got %q", path)
	}
}

func TestKPIsAndUsage(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	code, m, _ := v.do("GET", "/api/deals/orion/kpis", "u-dl", nil)
	if code != 200 || len(m["agentic"].([]any)) < 6 {
		t.Fatalf("kpis: %d %v", code, m)
	}
	_, m, _ = v.do("GET", "/api/admin/usage", "u-adm", nil)
	if m["usage"].(map[string]any)["pages"].(float64) < 1 {
		t.Fatal("usage should count ingested pages")
	}
}

// ---------- OIDC with a mock identity provider ----------

func TestOIDCSignInAndStepUpMFA(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	var idp *httptest.Server
	nonce := ""
	amr := []string{"pwd"}
	idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]string{"issuer": idp.URL, "authorization_endpoint": idp.URL + "/authorize", "token_endpoint": idp.URL + "/token", "jwks_uri": idp.URL + "/jwks"})
		case "/jwks":
			json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kty": "RSA", "kid": "k1", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
		case "/authorize":
			nonce = r.URL.Query().Get("nonce")
			http.Redirect(w, r, r.URL.Query().Get("redirect_uri")+"?code=abc&state="+url.QueryEscape(r.URL.Query().Get("state")), http.StatusFound)
		case "/token":
			_ = r.ParseForm()
			if r.Form.Get("code_verifier") == "" {
				http.Error(w, "pkce required", 400)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"id_token": signJWT(key, map[string]any{"iss": idp.URL, "aud": "accreta", "sub": "123", "email": "elena.rossi@helix.example", "name": "Elena Rossi", "nonce": nonce, "amr": amr, "exp": time.Now().Add(time.Hour).Unix()})})
		}
	}))
	defer idp.Close()

	v := newEnv(t, "oidc")
	v.api.Auth.Issuer, v.api.Auth.ClientID, v.api.Auth.RedirectURL, v.api.Auth.RequireMFA = idp.URL, "accreta", v.srv.URL+"/api/auth/callback", true
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if resp, _ := c.Get(v.srv.URL + "/api/me"); resp.StatusCode != 401 {
		t.Fatalf("unauthenticated request should be 401, got %d", resp.StatusCode)
	}
	resp, err := c.Get(v.srv.URL + "/api/auth/login")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	resp, _ = c.Get(v.srv.URL + "/api/me")
	var me domain.User
	_ = json.NewDecoder(resp.Body).Decode(&me)
	if me.ID != "u-cfo" {
		t.Fatalf("expected Elena mapped by email, got %+v", me)
	}
	// header spoofing is ignored in OIDC mode
	req, _ := http.NewRequest("GET", v.srv.URL+"/api/me", nil)
	req.Header.Set("X-User-Id", "u-adm")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 401 {
		t.Fatal("X-User-Id must not authenticate in OIDC mode")
	}
	// approvals need MFA
	v.runOrion()
	gid := v.gate("orion", "synergy_total")
	req, _ = http.NewRequest("POST", v.srv.URL+"/api/gates/"+gid+"/decide", strings.NewReader(`{"decision":"approved"}`))
	resp, _ = c.Do(req)
	if resp.StatusCode != 403 {
		t.Fatalf("approval without MFA should be refused, got %d", resp.StatusCode)
	}
	amr = []string{"pwd", "mfa"}
	resp, _ = c.Get(v.srv.URL + "/api/auth/login")
	resp.Body.Close()
	req, _ = http.NewRequest("POST", v.srv.URL+"/api/gates/"+gid+"/decide", strings.NewReader(`{"decision":"approved"}`))
	resp, _ = c.Do(req)
	if resp.StatusCode != 200 {
		t.Fatalf("approval with MFA should succeed, got %d", resp.StatusCode)
	}
}

func signJWT(key *rsa.PrivateKey, claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	p, _ := json.Marshal(claims)
	in := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(p)
	sum := sha256.Sum256([]byte(in))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// Regression: handlers must never nest read locks (a waiting writer would deadlock them).
func TestConcurrentReadsAndWritesDoNotDeadlock(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg = make(chan struct{}, 64)
		for i := 0; i < 200; i++ {
			wg <- struct{}{}
			go func(i int) {
				defer func() { <-wg }()
				paths := []string{"/api/deals/orion/findings", "/api/deals/orion", "/api/deals/orion/findings/F-03", "/api/deals/orion/kpis", "/api/notifications"}
				v.do("GET", paths[i%len(paths)], "u-tdl", nil)
				if i%10 == 0 {
					_, _ = v.e.AddEvidence("orion", "u-tdl", fmt.Sprintf("note-%d.txt", i), fmt.Sprintf("note %d", i), "upload", "target", "")
				}
			}(i)
		}
		for i := 0; i < cap(wg); i++ {
			wg <- struct{}{}
		}
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("deadlock: concurrent requests did not finish")
	}
}
