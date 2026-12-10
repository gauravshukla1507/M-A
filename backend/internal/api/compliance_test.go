package api

import (
	"strings"
	"testing"

	"github.com/zensar/accreta/internal/seed"
	"github.com/zensar/accreta/internal/store"
)

func TestPersonalDataIsRedactedOnIngest(t *testing.T) {
	v := newEnv(t, "demo")
	doc := "Retention letter for the CTO. Reach her on cto@target.example or +1 415 555 0134. SSN 123-45-6789."
	ev, err := v.e.AddEvidence("orion", "u-dl", "cto-retention.docx", doc, "upload", "target", "confidential")
	if err != nil {
		t.Fatal(err)
	}
	if ev.Redactions["EMAIL"] != 1 || ev.Redactions["PHONE"] != 1 || ev.Redactions["NATIONAL_ID"] != 1 {
		t.Fatalf("redactions = %v", ev.Redactions)
	}
	v.s.Read(func(st *store.State) {
		raw := st.Raw[ev.ID]
		if strings.Contains(raw, "cto@target") || strings.Contains(raw, "123-45-6789") {
			t.Fatalf("stored text still has personal data: %s", raw)
		}
		for _, c := range ev.Chunks {
			if strings.Contains(c.Text, "555 0134") {
				t.Fatalf("chunk still has a phone number: %s", c.Text)
			}
		}
	})
	// a re-upload of the same original is still caught as a duplicate
	if _, err := v.e.AddEvidence("orion", "u-dl", "again.docx", doc, "upload", "target", "confidential"); err == nil {
		t.Fatal("duplicate of redacted original accepted")
	}
	// the deal lead can switch redaction off, and that is audited
	if code, m, _ := v.do("PATCH", "/api/deals/orion/settings", "u-dl", map[string]any{"keepPersonalData": true}); code != 200 {
		t.Fatalf("settings: %d %v", code, m)
	}
	ev2, _ := v.e.AddEvidence("orion", "u-dl", "kept.docx", "Ping ops@target.example", "upload", "target", "confidential")
	if ev2.Redactions != nil {
		t.Fatalf("redaction should be off: %v", ev2.Redactions)
	}
	if _, err := v.e.AddEvidence("orion", "u-dl", "x.docx", "text", "upload", "target", "top_secret"); err == nil {
		t.Fatal("unknown label accepted")
	}
}

func TestCleanTeamEvidenceNeedsClearance(t *testing.T) {
	v := newEnv(t, "demo")
	ev, err := v.e.AddEvidence("orion", "u-dl", "customer-pricing.xlsx", "Top 20 customer prices and discounts", "upload", "target", "clean_team")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, _ := v.do("GET", "/api/deals/orion/evidence/"+ev.ID, "u-tdl", nil); code != 404 {
		t.Fatalf("uncleared reviewer read clean-team evidence: %d", code)
	}
	if code, _, _ := v.do("PUT", "/api/users/u-tdl/clearance", "u-dl", map[string]any{"clearance": []string{"clean_team"}}); code != 403 {
		t.Fatalf("deal lead changed a clearance: %d", code)
	}
	if code, _, _ := v.do("PUT", "/api/users/u-tdl/clearance", "u-adm", map[string]any{"clearance": []string{"standard"}}); code != 409 {
		t.Fatalf("non-restricted clearance accepted: %d", code)
	}
	if code, m, _ := v.do("PUT", "/api/users/u-tdl/clearance", "u-adm", map[string]any{"clearance": []string{"clean_team"}}); code != 200 {
		t.Fatalf("admin clearance: %d %v", code, m)
	}
	if code, _, _ := v.do("GET", "/api/deals/orion/evidence/"+ev.ID, "u-tdl", nil); code != 200 {
		t.Fatalf("cleared reviewer refused: %d", code)
	}
}

func TestFindingsInheritRestrictedLabelsAndLeaveTheMemo(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	var fid, title string
	v.s.Write(func(st *store.State) {
		d := st.Deal("orion")
		for _, f := range d.Findings {
			if f.Label != "hr_sensitive" && len(f.Evidence) > 0 {
				if ev := d.EvidenceByID(f.Evidence[0].EvidenceID); ev != nil {
					ev.Label = "clean_team"
					fid, title = f.ID, f.Title
					break
				}
			}
		}
	})
	if fid == "" {
		t.Fatal("no finding with evidence")
	}
	// labels are inherited after the next agent step; run the hook directly
	v.s.Write(func(st *store.State) { inheritForTest(st.Deal("orion")) })
	_, fw, _ := v.do("GET", "/api/deals/orion/findings/"+fid, "u-rev", nil)
	f := fw["finding"].(map[string]any)
	if f["redacted"] != true || strings.Contains(f["title"].(string), title) {
		t.Fatalf("uncleared reviewer saw a clean-team finding: %v", f)
	}
	if !strings.Contains(f["title"].(string), "clean-team") {
		t.Fatalf("redacted title should name the tier: %v", f["title"])
	}
	if code, m, _ := v.do("POST", "/api/deals/orion/findings/"+fid+"/action", "u-dl", map[string]string{"action": "approve"}); code != 200 {
		t.Fatalf("approve: %d %v", code, m)
	}
	if code, _, _ := v.do("POST", "/api/deals/orion/memo", "u-dl", nil); code != 200 {
		t.Fatalf("memo: %d", code)
	}
	_, memo, body := v.do("GET", "/api/deals/orion/memo", "u-dl", nil)
	if strings.Contains(string(body), title) {
		t.Fatal("restricted finding leaked into the memo")
	}
	if !strings.Contains(string(body), "held back") {
		t.Fatalf("memo should say restricted findings were held back: %v", memo["gaps"])
	}
}

func TestInsiderListAndAcknowledgement(t *testing.T) {
	v := newEnv(t, "demo")
	_, list, body := v.do("GET", "/api/deals/orion/insiders", "u-dl", nil)
	_ = list
	if !strings.Contains(string(body), "Priya") || !strings.Contains(string(body), "Marcus") {
		t.Fatalf("members should be on the insider list: %s", body)
	}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/settings", "u-dl", map[string]any{"requireInsiderAck": true}); code != 200 {
		t.Fatal("settings")
	}
	if code, m, _ := v.do("GET", "/api/deals/orion/findings", "u-tdl", nil); code != 403 || m["error"] != "insider_ack_required" {
		t.Fatalf("unacknowledged member read findings: %d %v", code, m)
	}
	_, deal, _ := v.do("GET", "/api/deals/orion", "u-tdl", nil)
	if deal["topFindings"] != nil {
		t.Fatalf("deal summary leaked findings before acknowledgement: %v", deal["topFindings"])
	}
	_, c, _ := v.do("GET", "/api/deals/orion/compliance", "u-tdl", nil)
	if c["needsAck"] != true {
		t.Fatalf("compliance: %v", c)
	}
	if code, _, _ := v.do("POST", "/api/deals/orion/insiders/ack", "u-tdl", nil); code != 200 {
		t.Fatal("ack")
	}
	if code, _, _ := v.do("GET", "/api/deals/orion/findings", "u-tdl", nil); code != 200 {
		t.Fatalf("acknowledged member still blocked: %d", code)
	}
	if code, _, _ := v.do("GET", "/api/deals/orion/findings", "u-adm", nil); code != 200 {
		t.Fatalf("admin blocked: %d", code)
	}

	if code, _, _ := v.do("POST", "/api/deals/orion/insiders/ack", "u-dl", nil); code != 200 {
		t.Fatal("deal lead ack")
	}
	// advisers are wall-crossed by the deal lead, not by a reviewer
	adv := map[string]any{"name": "=HYPERLINK(\"x\") Smith", "company": "Northgate Advisory LLP", "reason": "Financial adviser on QoE", "email": "a@northgate.example"}
	v.do("POST", "/api/deals/orion/insiders/ack", "u-rev", nil)
	if code, _, _ := v.do("POST", "/api/deals/orion/insiders", "u-rev", adv); code != 403 {
		t.Fatalf("reviewer wall-crossed an adviser: %d", code)
	}
	code, x, _ := v.do("POST", "/api/deals/orion/insiders", "u-dl", adv)
	if code != 200 {
		t.Fatalf("add adviser: %d %v", code, x)
	}
	// leaving the team ends insider status
	if code, _, _ := v.do("POST", "/api/deals/orion/team", "u-dl", map[string]string{"userId": "u-rev", "action": "remove"}); code != 200 {
		t.Fatal("remove")
	}
	var ceased bool
	v.s.Read(func(st *store.State) {
		for _, e := range st.Deal("orion").Insiders {
			if e.UserID == "u-rev" {
				ceased = e.CeasedAt != nil
			}
		}
	})
	if !ceased {
		t.Fatal("removed member still an active insider")
	}
	code, _, csv := v.do("GET", "/api/deals/orion/insiders/export", "u-dl", nil)
	if code != 200 || !strings.HasPrefix(string(csv), "First name(s),Surname(s)") {
		t.Fatalf("export: %d %s", code, csv)
	}
	if strings.Contains(string(csv), "\n=HYPERLINK") || !strings.Contains(string(csv), "'=HYPERLINK") {
		t.Fatalf("formula not neutralised: %s", csv)
	}
	if code, _, _ := v.do("POST", "/api/deals/orion/insiders/"+x["id"].(string)+"/cease", "u-dl", nil); code != 200 {
		t.Fatal("cease")
	}
}

func TestRegionPinning(t *testing.T) {
	t.Setenv("ACCRETA_REGION", "eu")
	v := newEnv(t, "demo")
	if code, _, _ := v.do("POST", "/api/deals", "u-dl", map[string]any{"codename": "VEGA", "region": "us"}); code != 409 {
		t.Fatalf("US-pinned deal created on an EU server: %d", code)
	}
	code, m, _ := v.do("POST", "/api/deals", "u-dl", map[string]any{"codename": "VEGA", "region": "eu", "thesis": "Buy a payments platform"})
	if code != 201 {
		t.Fatalf("create: %d %v", code, m)
	}
	id := m["id"].(string)
	if code, _, _ := v.do("PATCH", "/api/deals/"+id+"/settings", "u-dl", map[string]any{"region": "us"}); code != 409 {
		t.Fatalf("re-pinned to another region: %d", code)
	}
	// no model region declared: the model is not called for a pinned deal
	f := &fakeModel{model: "claude-sonnet-5-5"}
	v.e.LLM = f
	seed.SetMandate(v.s, v.e, id, "u-dl")
	if f.calls != 0 {
		t.Fatalf("model called for an EU-pinned deal with no model region: %d", f.calls)
	}
	t.Setenv("ACCRETA_MODEL_REGION", "eu")
	seed.SetMandate(v.s, v.e, id, "u-dl")
	if f.calls != 1 {
		t.Fatalf("in-region model not called: %d", f.calls)
	}
	_, c, _ := v.do("GET", "/api/deals/"+id+"/compliance", "u-dl", nil)
	if !strings.Contains(c["residency"].(string), "model calls stay in region") {
		t.Fatalf("residency: %v", c["residency"])
	}
}
