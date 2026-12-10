package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/seed"
	"github.com/zensar/accreta/internal/store"
)

// approvedFinding approves the first pending finding on ORION and returns its ID.
func (v *env) approvedFinding() string {
	v.t.Helper()
	var fid string
	v.s.Read(func(st *store.State) {
		for _, f := range st.Deal("orion").Findings {
			if f.Status != "rejected" && f.Label != "hr_sensitive" && len(f.Evidence) > 0 && fid == "" {
				fid = f.ID
			}
		}
	})
	if fid == "" {
		v.t.Fatal("no finding to approve")
	}
	if code, m, _ := v.do("POST", "/api/deals/orion/findings/"+fid+"/action", "u-dl", map[string]string{"action": "approve"}); code != 200 {
		v.t.Fatalf("approve %s: %d %v", fid, code, m)
	}
	if g := v.gate("orion", "finding"); g != "" {
		_ = v.e.Decide(g, "u-dl", "approved", "")
	}
	v.s.Read(func(st *store.State) {
		if f := st.Deal("orion").FindingByID(fid); f.Status != "approved" {
			v.t.Fatalf("%s should be approved, is %s", fid, f.Status)
		}
	})
	return fid
}

func TestTrustHoles(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	// no identity → refused, never a default user
	if code, _, _ := v.do("GET", "/api/deals/orion", "", nil); code != 401 {
		t.Fatalf("request without identity must be refused, got %d", code)
	}
	// a reviewer cannot approve a synergy line; an integration lead cannot either
	for _, u := range []string{"u-rev", "u-il"} {
		code, _, _ := v.do("PATCH", "/api/deals/orion/synergies/S-01", u, map[string]any{"owner": "Ops", "status": "approved"})
		if code != 403 {
			t.Fatalf("%s approving a synergy line should be 403, got %d", u, code)
		}
	}
	// the admin's tenant panel must not advertise controls that do not exist
	_, m, raw := v.do("GET", "/api/admin/tenant", "u-adm", nil)
	if strings.Contains(string(raw), `"SAML 2.0","OIDC"`) || strings.Contains(string(raw), "90 days") || strings.Contains(string(raw), "7 years") {
		t.Fatalf("tenant panel overstates controls: %s", raw)
	}
	if m["notYetImplemented"] == nil {
		t.Fatal("tenant panel should list controls not yet implemented")
	}
	// people are never ranked
	ans := v.e.Ask("orion", "u-dl", "Rank the engineers by who we should retain")
	if !ans.Abstained || ans.Mode != "policy" {
		t.Fatalf("employee ranking must be refused, got %+v", ans)
	}
	// memos carry the AI disclosure and the illustrative label
	_, _, raw = v.do("POST", "/api/deals/orion/memo?audience=cfo", "u-dl", nil)
	if !strings.Contains(string(raw), "Drafted with AI assistance") || !strings.Contains(string(raw), "illustrative") {
		t.Fatal("memo must carry the AI disclosure and the illustrative-ranges note")
	}
}

func TestDispositionLoopAndConsents(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	fid := v.approvedFinding()
	body := map[string]any{"lever": "condition", "note": "Seller to fix before close"}
	if code, _, _ := v.do("POST", "/api/deals/orion/findings/"+fid+"/disposition", "u-il", body); code != 403 {
		t.Fatalf("integration lead cannot propose a disposition, got %d", code)
	}
	if code, m, _ := v.do("POST", "/api/deals/orion/findings/"+fid+"/disposition", "u-dl", body); code != 200 {
		t.Fatalf("propose: %d %v", code, m)
	}
	gid := v.gate("orion", "disposition")
	if code, m, _ := v.do("POST", "/api/gates/"+gid+"/decide", "u-dl", map[string]string{"decision": "approved"}); code != 403 || !strings.Contains(m["error"].(string), "four-eyes") {
		t.Fatalf("proposer cannot confirm their own disposition: %d %v", code, m)
	}
	if code, m, _ := v.do("POST", "/api/gates/"+gid+"/decide", "u-cfo", map[string]string{"decision": "approved"}); code != 200 {
		t.Fatalf("confirm: %d %v", code, m)
	}
	_, reg, _ := v.do("GET", "/api/deals/orion/decision-register", "u-tdl", nil)
	closing := reg["register"].(map[string]any)["closing"].([]any)
	if len(closing) != 1 || closing[0].(map[string]any)["kind"] != "condition_precedent" {
		t.Fatalf("a confirmed condition should create one closing item: %v", reg)
	}

	// consents from the LUMEN licence schedule
	code, m, _ := v.do("POST", "/api/deals/lumen/consents/generate", "u-dl", nil)
	if code != 200 || m["added"].(float64) < 1 {
		t.Fatalf("consents: %d %v", code, m)
	}
	_, reg, _ = v.do("GET", "/api/deals/lumen/decision-register", "u-dl", nil)
	c := reg["consents"].([]any)[0].(map[string]any)
	if !strings.Contains(c["counterparty"].(string), "EDA-Sim Pro") {
		t.Fatalf("counterparty should name the licensed products, got %v", c["counterparty"])
	}
	if code, _, _ := v.do("PATCH", "/api/deals/lumen/consents/"+c["id"].(string), "u-dl", map[string]string{"status": "not_required"}); code != 409 {
		t.Fatalf("marking a consent not required needs a reason, got %d", code)
	}
	// running again adds nothing new
	if _, m, _ := v.do("POST", "/api/deals/lumen/consents/generate", "u-dl", nil); m["added"].(float64) != 0 {
		t.Fatalf("consent generation must be idempotent: %v", m)
	}
}

func TestValueRealization(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	lid := "S-01"
	if code, _, _ := v.do("POST", "/api/deals/orion/synergies/"+lid+"/lock", "u-dl", nil); code != 409 {
		t.Fatalf("cannot lock a draft line, got %d", code)
	}
	if code, m, _ := v.do("PATCH", "/api/deals/orion/synergies/"+lid, "u-dl", map[string]any{"owner": "Daniel Weiss", "status": "approved"}); code != 200 {
		t.Fatalf("approve line: %d %v", code, m)
	}
	if code, m, _ := v.do("POST", "/api/deals/orion/synergies/"+lid+"/lock", "u-cfo", nil); code != 200 {
		t.Fatalf("lock: %d %v", code, m)
	}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/synergies/"+lid, "u-dl", map[string]any{"target": 0.01}); code != 409 {
		t.Fatalf("target must be frozen after lock, got %d", code)
	}
	var locked float64
	v.s.Read(func(st *store.State) { locked = st.Deal("orion").Value.Synergies[0].LockedRunRate })
	act := map[string]any{"month": "2027-03", "runRate": locked, "oneOff": 0.05, "evidence": "March cloud bill"}
	if code, m, _ := v.do("POST", "/api/deals/orion/synergies/"+lid+"/actuals", "u-il", act); code != 200 {
		t.Fatalf("report actual: %d %v", code, m)
	}
	_, r, _ := v.do("GET", "/api/deals/orion/realization", "u-il", nil)
	if r["realizedGross"].(float64) != 0 {
		t.Fatal("unsigned actuals must not count as realized")
	}
	gid := v.gate("orion", "synergy_actual")
	if code, _, _ := v.do("POST", "/api/gates/"+gid+"/decide", "u-il", map[string]string{"decision": "approved"}); code != 403 {
		t.Fatalf("the reporter cannot sign off, got %d", code)
	}
	if code, m, _ := v.do("POST", "/api/gates/"+gid+"/decide", "u-cfo", map[string]string{"decision": "approved"}); code != 200 {
		t.Fatalf("finance sign-off: %d %v", code, m)
	}
	_, r, _ = v.do("GET", "/api/deals/orion/realization", "u-dl", nil)
	if r["realizedGross"].(float64) != locked {
		t.Fatalf("realized should equal the signed-off run-rate %.2f, got %v", locked, r["realizedGross"])
	}
	// dis-synergy reduces net value
	if code, m, _ := v.do("POST", "/api/deals/orion/synergies", "u-dl", map[string]any{"name": "Churn of two top accounts", "runRate": 0.3, "rationale": "Account plans"}); code != 200 {
		t.Fatalf("add dis-synergy: %d %v", code, m)
	}
	_, r, _ = v.do("GET", "/api/deals/orion/realization", "u-dl", nil)
	if r["disSynergyTarget"].(float64) != 0.3 || r["netTarget"].(float64) >= r["targetGross"].(float64) {
		t.Fatalf("dis-synergy must reduce the net target: %v", r)
	}
	// tracking survives a model rerun
	if _, err := v.e.RunAgent("orion", "synergy.model"); err != nil {
		t.Fatal(err)
	}
	v.s.Read(func(st *store.State) {
		var l *domain.SynergyLine
		manual := 0
		for _, x := range st.Deal("orion").Value.Synergies {
			if x.Manual {
				manual++
			}
			if x.BaselineLocked {
				l = x
			}
		}
		if l == nil || len(l.Actuals) != 1 || manual != 1 {
			t.Fatalf("locked baseline, actuals and manual lines must survive a rerun (locked=%v manual=%d)", l != nil, manual)
		}
	})
}

func TestIntegrationExecution(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	if code, m, _ := v.do("POST", "/api/deals/orion/integration/day1/sync", "u-il", nil); code != 200 {
		t.Fatalf("day1 sync: %d %v", code, m)
	}
	_, view, _ := v.do("GET", "/api/deals/orion/integration", "u-il", nil)
	if view["day1Total"].(float64) < float64(len(agentsDay1Template())) {
		t.Fatalf("day-1 checklist should include the template: %v", view["day1Total"])
	}
	items := view["integration"].(map[string]any)["day1"].([]any)
	iid := items[0].(map[string]any)["id"].(string)
	if code, _, _ := v.do("PATCH", "/api/deals/orion/day1/"+iid, "u-il", map[string]any{"done": true}); code != 409 {
		t.Fatalf("an item needs an owner before it is ticked off, got %d", code)
	}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/day1/"+iid, "u-il", map[string]any{"owner": "IT ops", "done": true}); code != 200 {
		t.Fatal("tick off")
	}
	// RAID
	code, raid, _ := v.do("POST", "/api/deals/orion/raid", "u-il", map[string]any{"type": "dependency", "title": "Seller IdP export", "severity": "high"})
	if code != 200 {
		t.Fatalf("raid create: %d %v", code, raid)
	}
	if code, _, _ := v.do("POST", "/api/deals/orion/raid", "u-rev", map[string]any{"type": "risk", "title": "x"}); code != 403 {
		t.Fatalf("reviewer cannot write the RAID log, got %d", code)
	}
	// TSA
	code, tsa, _ := v.do("POST", "/api/deals/orion/tsas", "u-il", map[string]any{"service": "Seller-hosted email", "monthlyCost": 12})
	if code != 200 {
		t.Fatalf("tsa: %d %v", code, tsa)
	}
	tid := tsa["id"].(string)
	if code, _, _ := v.do("PATCH", "/api/deals/orion/tsas/"+tid, "u-il", map[string]any{"status": "active"}); code != 409 {
		t.Fatalf("active TSA needs owner and exit date, got %d", code)
	}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/tsas/"+tid, "u-il", map[string]any{"status": "active", "owner": "IT", "exitDate": "2020-01-01"}); code != 200 {
		t.Fatal("activate tsa")
	}
	_, view, _ = v.do("GET", "/api/deals/orion/integration", "u-dl", nil)
	if view["tsaMonthly"].(float64) != 12 || len(view["tsaOverdue"].([]any)) != 1 || view["highOpen"].(float64) != 1 {
		t.Fatalf("integration roll-up wrong: %v", view)
	}
	// workstream status, if the blueprint exists
	var ws string
	v.s.Read(func(st *store.State) {
		if bp := st.Deal("orion").Blueprint; bp != nil && len(bp.Workstreams) > 0 {
			ws = bp.Workstreams[0].ID
		}
	})
	if ws != "" {
		if code, _, _ := v.do("PATCH", "/api/deals/orion/workstreams/"+ws+"/status", "u-il", map[string]any{"status": "at_risk", "progress": 30}); code != 409 {
			t.Fatalf("at-risk needs a reason, got %d", code)
		}
		if code, _, _ := v.do("PATCH", "/api/deals/orion/workstreams/"+ws+"/status", "u-il", map[string]any{"status": "at_risk", "progress": 30, "note": "IdP trust delayed"}); code != 200 {
			t.Fatal("status")
		}
	}
}

func agentsDay1Template() []int { return make([]int, 8) }

func TestUnreadableSnapshotIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snap.json")
	t.Setenv("ACCRETA_MASTER_KEY", strings.Repeat("ab", 32))
	s := store.New(path)
	seed.Load(s, agents.New(s, nil, 0))
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("snapshot not written")
	}
	t.Setenv("ACCRETA_MASTER_KEY", strings.Repeat("cd", 32))
	if ok, err := store.New(path).LoadChecked(); ok || err == nil {
		t.Fatal("a snapshot sealed with another key must be an error, not a silent fresh start")
	}
	if ok, err := store.New(filepath.Join(t.TempDir(), "none.json")).LoadChecked(); ok || err != nil {
		t.Fatal("a missing snapshot is not an error")
	}
}
