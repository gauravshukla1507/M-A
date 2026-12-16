package api

import (
	"strings"
	"testing"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

func TestFilingScreenThresholds(t *testing.T) {
	hits := agents.ScreenFilings(domain.ClosingFacts{DealValue: 500, USNexus: true, TargetUK: 140, IndiaSubstantialOps: true,
		AcquirerForeignToUS: true, TargetUSCriticalTech: true, AcquirerLandBorderOwner: true, TargetIndian: true})
	for _, k := range []string{"us_hsr", "uk_cma", "in_cci", "us_cfius", "in_pn3"} {
		if hits[k] == "" {
			t.Errorf("%s should be flagged: %v", k, hits)
		}
	}
	if !strings.Contains(hits["us_hsr"], "$110,000") {
		t.Errorf("HSR fee tier for $500M should be $110,000: %s", hits["us_hsr"])
	}
	// below every threshold: nothing
	if h := agents.ScreenFilings(domain.ClosingFacts{DealValue: 100, USNexus: true, TargetUK: 50}); len(h) != 0 {
		t.Errorf("small deal should trigger nothing, got %v", h)
	}
	// ₹2,000 crore ≈ $235M at ₹85: $200M is under, $240M is over
	if agents.ScreenFilings(domain.ClosingFacts{DealValue: 200, IndiaSubstantialOps: true})["in_cci"] != "" {
		t.Error("$200M is below the CCI deal-value threshold")
	}
	if agents.ScreenFilings(domain.ClosingFacts{DealValue: 240, IndiaSubstantialOps: true})["in_cci"] == "" {
		t.Error("$240M is above the CCI deal-value threshold")
	}
}

func TestClearancesAndGunJumping(t *testing.T) {
	v := newEnv(t, "demo")
	// an integration lead cannot run the screen
	if code, _, _ := v.do("PUT", "/api/deals/orion/closing/facts", "u-il", map[string]any{"dealValue": 500}); code != 403 {
		t.Fatalf("integration lead screening: want 403, got %d", code)
	}
	if code, m, _ := v.do("PUT", "/api/deals/orion/closing/facts", "u-dl", map[string]any{"dealValue": 500, "usNexus": true}); code != 200 {
		t.Fatalf("screen: %d %v", code, m)
	}
	var fid string
	v.s.Read(func(st *store.State) {
		for _, f := range st.Deal("orion").Filings {
			if f.Regime == "us_hsr" {
				fid = f.ID
			}
		}
	})
	if fid == "" {
		t.Fatal("HSR filing not created by the screen")
	}
	// filed status needs a filing date; the decision date is computed (30 calendar days)
	if code, _, _ := v.do("PATCH", "/api/deals/orion/filings/"+fid, "u-dl", map[string]any{"status": "filed"}); code != 409 {
		t.Fatalf("filed without a date should be 409, got %d", code)
	}
	_, m, _ := v.do("PATCH", "/api/deals/orion/filings/"+fid, "u-dl", map[string]any{"status": "filed", "filedAt": "2026-12-01"})
	if m["decisionDue"] != "2026-12-31" {
		t.Fatalf("decision due should be 2026-12-31, got %v", m["decisionDue"])
	}
	// long-stop before the critical path is flagged
	v.do("PUT", "/api/deals/orion/closing/long-stop", "u-dl", map[string]string{"date": "2026-12-20"})
	_, r, _ := v.do("GET", "/api/deals/orion/closing", "u-dl", nil)
	if r["longStopRisk"] != true || r["gunJumping"] == "" {
		t.Fatalf("readiness should flag long-stop risk and the gun-jumping guard: %v", r)
	}
	// gun-jumping: the deal cannot move to Integration and synergy actuals are refused
	if code, m, _ := v.do("PATCH", "/api/deals/orion/stage", "u-dl", map[string]string{"stage": "Integration"}); code != 409 || !strings.Contains(m["error"].(string), "gun-jumping") {
		t.Fatalf("closing with clearance pending should be 409 gun-jumping, got %d %v", code, m)
	}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/stage", "u-dl", map[string]string{"stage": "Nonsense"}); code != 400 {
		t.Fatalf("unknown stage should be 400, got %d", code)
	}
	v.s.Write(func(st *store.State) {
		d := st.Deal("orion")
		d.Value = &domain.ValueModel{Synergies: []*domain.SynergyLine{{ID: "S-GJ", DealID: "orion", Name: "test", BaselineLocked: true, LockedRunRate: 1, Stage: "planned", Owner: "Ops"}}}
	})
	code, m, _ := v.do("POST", "/api/deals/orion/synergies/S-GJ/actuals", "u-il", map[string]any{"month": "2026-11", "runRate": 0.5, "evidence": "cloud bill"})
	if code != 409 || !strings.Contains(m["error"].(string), "gun-jumping") {
		t.Fatalf("actual before clearance should be refused, got %d %v", code, m)
	}
	// conditional clearance needs its conditions; then closing is allowed
	if code, _, _ := v.do("PATCH", "/api/deals/orion/filings/"+fid, "u-dl", map[string]any{"status": "cleared_conditions"}); code != 409 {
		t.Fatalf("conditional clearance without conditions should be 409, got %d", code)
	}
	if code, m, _ := v.do("PATCH", "/api/deals/orion/filings/"+fid, "u-dl", map[string]any{"status": "cleared"}); code != 200 || m["decidedAt"] == "" {
		t.Fatalf("clear: %d %v", code, m)
	}
	if code, m, _ := v.do("PATCH", "/api/deals/orion/stage", "u-dl", map[string]string{"stage": "Integration"}); code != 200 {
		t.Fatalf("closing after clearance: %d %v", code, m)
	}
}

func TestSellerAITermsBlockModel(t *testing.T) {
	v := newEnv(t, "demo")
	if code, _, _ := v.do("PUT", "/api/deals/orion/seller-ai", "u-dl", map[string]any{"restriction": "prohibited"}); code != 409 {
		t.Fatalf("terms without a document reference should be 409, got %d", code)
	}
	if code, _, _ := v.do("PUT", "/api/deals/orion/seller-ai", "u-dl", map[string]any{"restriction": "consent_required", "documentRef": "NDA cl. 7.3"}); code != 200 {
		t.Fatalf("record terms: %d", code)
	}
	_, r, _ := v.do("GET", "/api/deals/orion/closing", "u-dl", nil)
	if r["modelAllowed"] != false || !strings.Contains(r["modelReason"].(string), "consent") {
		t.Fatalf("model must be blocked until consent is recorded: %v", r)
	}
	v.do("PUT", "/api/deals/orion/seller-ai", "u-dl", map[string]any{"restriction": "consent_required", "consentGranted": true, "documentRef": "Consent letter 2026-12-02"})
	_, r, _ = v.do("GET", "/api/deals/orion/closing", "u-dl", nil)
	if strings.Contains(r["modelReason"].(string), "NDA") {
		t.Fatalf("consent recorded: seller terms should no longer block: %v", r)
	}
}

func TestWIReadinessAndCovenantLever(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	fid := v.approvedFinding()
	_, r, _ := v.do("GET", "/api/deals/orion/wi-readiness", "u-dl", nil)
	if r["gaps"].(float64) == 0 {
		t.Fatal("ORION has no adviser findings: financial and tax should be gaps")
	}
	known := r["known"].([]any)
	if len(known) == 0 {
		t.Fatal("approved finding should be listed as a known matter")
	}
	// marking an area reviewed needs a report reference
	if code, _, _ := v.do("PUT", "/api/deals/orion/coverage/tax", "u-dl", map[string]any{"status": "reviewed_no_issues"}); code != 409 {
		t.Fatalf("reviewed without a report should be 409, got %d", code)
	}
	v.do("PUT", "/api/deals/orion/coverage/tax", "u-dl", map[string]any{"status": "reviewed_no_issues", "reportRef": "Tax DD report v2 §1"})
	_, r2, _ := v.do("GET", "/api/deals/orion/wi-readiness", "u-dl", nil)
	if r2["gaps"].(float64) != r["gaps"].(float64)-1 {
		t.Fatalf("marking tax reviewed should close one gap: %v → %v", r["gaps"], r2["gaps"])
	}
	// a pre-closing covenant becomes a closing item once confirmed by someone else
	if code, m, _ := v.do("POST", "/api/deals/orion/findings/"+fid+"/disposition", "u-tdl", map[string]any{"lever": "covenant", "note": "seller upgrades the EOL database before close"}); code != 200 {
		t.Fatalf("propose covenant: %d %v", code, m)
	}
	if err := v.e.Decide(v.gate("orion", "disposition"), "u-cfo", "approved", ""); err != nil {
		t.Fatal(err)
	}
	v.s.Read(func(st *store.State) {
		found := false
		for _, c := range st.Deal("orion").Closing {
			found = found || (c.FindingID == fid && c.Kind == "pre_closing_covenant")
		}
		if !found {
			t.Fatal("confirmed covenant should create a pre_closing_covenant closing item")
		}
	})
}

func TestDay1GoNoGo(t *testing.T) {
	v := newEnv(t, "demo")
	if code, m, _ := v.do("POST", "/api/deals/orion/integration/day1/baseline", "u-il", nil); code != 200 || m["added"].(float64) < 10 {
		t.Fatalf("baseline: %d %v", code, m)
	}
	if code, _, _ := v.do("POST", "/api/deals/orion/integration/go-no-go", "u-il", map[string]string{"checkpoint": "T-14"}); code != 409 {
		t.Fatalf("go/no-go with critical items open should be 409, got %d", code)
	}
	v.s.Write(func(st *store.State) {
		for _, it := range st.Deal("orion").Integration.Day1 {
			if it.Critical {
				it.Done = true
			}
		}
	})
	_, rd, _ := v.do("GET", "/api/deals/orion/day1-readiness", "u-il", nil)
	if rd["ready"] != true {
		t.Fatalf("all critical items done should be ready: %v", rd)
	}
	if code, m, _ := v.do("POST", "/api/deals/orion/integration/go-no-go", "u-dl", map[string]string{"checkpoint": "T-14"}); code != 200 {
		t.Fatalf("request go/no-go: %d %v", code, m)
	}
	g := v.gate("orion", "day1_go")
	if err := v.e.Decide(g, "u-dl", "approved", ""); err == nil {
		t.Fatal("the requester must not decide their own go/no-go")
	}
	if err := v.e.Decide(g, "u-cfo", "approved", ""); err != nil {
		t.Fatal(err)
	}
	v.s.Read(func(st *store.State) {
		if gs := st.Deal("orion").Integration.GoNoGo; len(gs) != 1 || gs[0].Status != "go" {
			t.Fatalf("checkpoint should be recorded as go: %+v", gs)
		}
	})
}
