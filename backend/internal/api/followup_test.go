package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/zensar/accreta/internal/llm"
	"github.com/zensar/accreta/internal/seed"
	"github.com/zensar/accreta/internal/store"
)

// fakeModel stands in for the hosted model and reports fixed token counts.
type fakeModel struct {
	mu    sync.Mutex
	calls int
	model string
}

func (f *fakeModel) Name() string  { return "anthropic:" + f.model }
func (f *fakeModel) Model() string { return f.model }
func (f *fakeModel) Complete(ctx context.Context, system, prompt string) (llm.Reply, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	return llm.Reply{Text: `{"objectives":["Grow vertical SaaS revenue"],"valueLevers":["Consolidate hosting"],"dealBreakers":[],"hypotheses":[]}`,
		Model: f.model, InputTokens: 1000, OutputTokens: 500}, nil
}

func TestModelSpendIsMeteredAndTermsGateProduction(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	// rule-based agent steps are charged as simulated spend
	_, sp, _ := v.do("GET", "/api/deals/orion/spend", "u-dl", nil)
	if sp["simulatedUsd"].(float64) <= 0 || sp["meteredUsd"].(float64) != 0 {
		t.Fatalf("heuristic run should be simulated only: %v", sp)
	}

	f := &fakeModel{model: "claude-sonnet-5-5"}
	v.e.LLM = f
	seed.SetMandate(v.s, v.e, "orion", "u-dl")
	_, sp, _ = v.do("GET", "/api/deals/orion/spend", "u-dl", nil)
	// 1,000 in × $2/M + 500 out × $10/M = $0.007
	if got := sp["meteredUsd"].(float64); math.Abs(got-0.007) > 1e-9 {
		t.Fatalf("metered spend = %v, want 0.007", got)
	}
	if sp["inputTokens"].(float64) != 1000 || sp["outputTokens"].(float64) != 500 {
		t.Fatalf("tokens not recorded: %v", sp)
	}
	var total, parts float64
	v.s.Read(func(st *store.State) {
		b := st.Deal("orion").Deal.Budget
		total, parts = b.SpentUSD, b.MeteredUSD+b.SimulatedUSD
	})
	if math.Abs(total-parts) > 1e-6 {
		t.Fatalf("budget total %v must equal metered + simulated %v", total, parts)
	}

	// an unknown model is recorded but flagged as unpriced
	f.model = "some-future-model"
	seed.SetMandate(v.s, v.e, "orion", "u-dl")
	_, sp, _ = v.do("GET", "/api/deals/orion/spend", "u-dl", nil)
	if sp["unpriced"].(float64) != 1 {
		t.Fatalf("unpriced call should be counted: %v", sp)
	}
	f.model = "claude-sonnet-5-5"

	// in production, no model call until the provider terms are recorded
	t.Setenv("ACCRETA_ENV", "production")
	before := f.calls
	seed.SetMandate(v.s, v.e, "orion", "u-dl")
	if f.calls != before {
		t.Fatal("production must not call the model before provider terms are recorded")
	}
	terms := map[string]any{"provider": "Anthropic", "noTraining": true, "zeroRetention": true, "documentRef": "Commercial terms §4.2", "effectiveDate": "2026-11-01"}
	if code, _, _ := v.do("PUT", "/api/admin/model-terms", "u-dl", terms); code != 403 {
		t.Fatalf("only an admin records provider terms, got %d", code)
	}
	if code, _, _ := v.do("PUT", "/api/admin/model-terms", "u-adm", map[string]any{"provider": "Anthropic", "effectiveDate": "soon"}); code != 409 {
		t.Fatalf("incomplete terms must be refused, got %d", code)
	}
	partial := map[string]any{"provider": "Anthropic", "noTraining": true, "zeroRetention": false, "documentRef": "MSA", "effectiveDate": "2026-11-01"}
	if code, _, _ := v.do("PUT", "/api/admin/model-terms", "u-adm", partial); code != 200 {
		t.Fatal("record partial terms")
	}
	seed.SetMandate(v.s, v.e, "orion", "u-dl")
	if f.calls != before {
		t.Fatal("terms without zero retention must still block the model in production")
	}
	if code, _, _ := v.do("PUT", "/api/admin/model-terms", "u-adm", terms); code != 200 {
		t.Fatal("record terms")
	}
	// in production the deal also needs the seller's AI-use terms on record (FR-36)
	seed.SetMandate(v.s, v.e, "orion", "u-dl")
	if f.calls != before {
		t.Fatal("production must not call the model before the seller's AI-use terms are recorded")
	}
	if code, _, _ := v.do("PUT", "/api/deals/orion/seller-ai", "u-dl", map[string]any{"restriction": "none", "documentRef": "NDA cl. 9 (silent on AI)"}); code != 200 {
		t.Fatal("record seller AI terms")
	}
	seed.SetMandate(v.s, v.e, "orion", "u-dl")
	if f.calls != before+1 {
		t.Fatal("recorded terms should allow the model call")
	}
	_, ten, _ := v.do("GET", "/api/admin/tenant", "u-adm", nil)
	if !strings.HasPrefix(ten["modelTerms"].(string), "recorded: Anthropic") {
		t.Fatalf("tenant panel should show the recorded terms: %v", ten["modelTerms"])
	}
}

func TestIntegrationDependencies(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	v.do("POST", "/api/deals/orion/integration/day1/sync", "u-il", nil)
	_, r1, _ := v.do("POST", "/api/deals/orion/raid", "u-il", map[string]any{"type": "dependency", "title": "Seller IdP export", "due": "2027-06-01"})
	rid := r1["id"].(string)
	_, view, _ := v.do("GET", "/api/deals/orion/integration", "u-il", nil)
	d1 := view["integration"].(map[string]any)["day1"].([]any)[0].(map[string]any)["id"].(string)

	if code, _, _ := v.do("POST", "/api/deals/orion/integration/deps", "u-rev", map[string]any{"from": d1, "to": rid}); code != 403 {
		t.Fatalf("a reviewer cannot add dependencies, got %d", code)
	}
	if code, _, _ := v.do("POST", "/api/deals/orion/integration/deps", "u-il", map[string]any{"from": d1, "to": "RAID-999"}); code != 404 {
		t.Fatalf("unknown item should be 404, got %d", code)
	}
	code, dep, _ := v.do("POST", "/api/deals/orion/integration/deps", "u-il", map[string]any{"from": d1, "to": rid, "note": "access needs the IdP export"})
	if code != 200 {
		t.Fatalf("add dep: %d %v", code, dep)
	}
	if code, _, _ := v.do("POST", "/api/deals/orion/integration/deps", "u-il", map[string]any{"from": rid, "to": d1}); code != 409 {
		t.Fatalf("a loop must be refused, got %d", code)
	}
	// the waiting item cannot be finished while its blocker is open
	code, m, _ := v.do("PATCH", "/api/deals/orion/day1/"+d1, "u-il", map[string]any{"owner": "IT ops", "done": true})
	if code != 409 || !strings.Contains(m["error"].(string), rid) {
		t.Fatalf("blocked item ticked off: %d %v", code, m)
	}
	_, view, _ = v.do("GET", "/api/deals/orion/integration", "u-il", nil)
	if b := view["blocked"].(map[string]any)[d1]; b == nil {
		t.Fatalf("%s should show as blocked: %v", d1, view["blocked"])
	}
	// a TSA that must exit before the RAID item it waits on is due is a clash
	_, tsa, _ := v.do("POST", "/api/deals/orion/tsas", "u-il", map[string]any{"service": "Seller IdP", "exitDate": "2027-03-01"})
	if code, _, _ := v.do("POST", "/api/deals/orion/integration/deps", "u-il", map[string]any{"from": tsa["id"], "to": rid}); code != 200 {
		t.Fatal("add tsa dep")
	}
	_, view, _ = v.do("GET", "/api/deals/orion/integration", "u-il", nil)
	if view["depClashes"].(float64) != 1 {
		t.Fatalf("expected one date clash: %v", view["deps"])
	}
	// finish the blocker, then the waiting item can be finished
	if code, _, _ := v.do("PATCH", "/api/deals/orion/raid/"+rid, "u-il", map[string]any{"owner": "Daniel", "status": "closed"}); code != 200 {
		t.Fatal("close raid")
	}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/day1/"+d1, "u-il", map[string]any{"owner": "IT ops", "done": true}); code != 200 {
		t.Fatal("unblocked item should tick off")
	}
	if code, _, _ := v.do("DELETE", "/api/deals/orion/integration/deps/"+dep["id"].(string), "u-il", nil); code != 200 {
		t.Fatal("remove dep")
	}
	// blueprint order shows up as derived dependencies that cannot be deleted here
	_, view, _ = v.do("GET", "/api/deals/orion/integration", "u-il", nil)
	for _, x := range view["deps"].([]any) {
		dv := x.(map[string]any)
		if dv["derived"] == true {
			if code, _, _ := v.do("DELETE", "/api/deals/orion/integration/deps/"+dv["id"].(string), "u-il", nil); code != 409 {
				t.Fatalf("blueprint dependency deletion should be 409, got %d", code)
			}
			break
		}
	}
}

func TestTrackerPushIsIdempotent(t *testing.T) {
	var mu sync.Mutex
	var jiraBodies []map[string]any
	var snCount int
	failRef := ""
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/rest/api/3/issue":
			if user != "pm@acq.example" || pass != "jira-token" {
				w.WriteHeader(401)
				return
			}
			fields := body["fields"].(map[string]any)
			if failRef != "" && strings.Contains(fields["summary"].(string), failRef) {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(map[string]any{"errorMessages": []string{"Field 'summary' is invalid"}})
				return
			}
			jiraBodies = append(jiraBodies, fields)
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]string{"key": "INT-" + string(rune('A'+len(jiraBodies)))})
		case "/api/now/table/task":
			if user != "svc" || pass != "sn-pass" {
				w.WriteHeader(401)
				return
			}
			snCount++
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]any{"result": map[string]string{"sys_id": "abc", "number": "TASK0001"}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer mock.Close()

	v := newEnv(t, "demo")
	v.runOrion()
	if code, _, _ := v.do("POST", "/api/deals/orion/integration/push", "u-il", map[string]any{"system": "jira"}); code != 409 {
		t.Fatalf("unconfigured tracker should be 409, got %d", code)
	}
	t.Setenv("JIRA_BASE_URL", mock.URL)
	t.Setenv("JIRA_EMAIL", "pm@acq.example")
	t.Setenv("JIRA_API_TOKEN", "jira-token")
	t.Setenv("JIRA_PROJECT_KEY", "INT")
	t.Setenv("SERVICENOW_INSTANCE_URL", mock.URL)
	t.Setenv("SERVICENOW_USER", "svc")
	t.Setenv("SERVICENOW_PASSWORD", "sn-pass")

	v.s.Write(func(st *store.State) { st.Deal("orion").Blueprint.Status = "draft" })
	if code, _, _ := v.do("POST", "/api/deals/orion/integration/push", "u-il", map[string]any{"system": "jira", "scope": "milestones"}); code != 409 {
		t.Fatalf("milestones of a draft blueprint must not be pushed, got %d", code)
	}
	var milestones int
	var target string
	v.s.Write(func(st *store.State) {
		d := st.Deal("orion")
		d.Blueprint.Status = "baselined"
		target = d.Deal.Target
		for _, w := range d.Blueprint.Workstreams {
			milestones += len(w.Milestones)
		}
	})
	v.do("POST", "/api/deals/orion/raid", "u-il", map[string]any{"type": "risk", "title": "Seller IdP export late", "severity": "high"})
	if code, _, _ := v.do("POST", "/api/deals/orion/integration/push", "u-rev", map[string]any{"system": "jira"}); code != 403 {
		t.Fatalf("a reviewer cannot push, got %d", code)
	}

	failRef = "Seller IdP export late"
	code, res, _ := v.do("POST", "/api/deals/orion/integration/push", "u-il", map[string]any{"system": "jira"})
	if code != 200 || len(res["pushed"].([]any)) != milestones || len(res["failed"].([]any)) != 1 {
		t.Fatalf("first push: %d %v (want %d pushed, 1 failed)", code, res, milestones)
	}
	for _, b := range jiraBodies {
		if s := b["summary"].(string); !strings.HasPrefix(s, "[ORION]") || strings.Contains(s, target) {
			t.Fatalf("summary must carry the codename, not the target name: %q", s)
		}
	}
	// the retry creates only what failed
	failRef = ""
	_, res, _ = v.do("POST", "/api/deals/orion/integration/push", "u-il", map[string]any{"system": "jira"})
	if len(res["pushed"].([]any)) != 1 || res["skipped"].(float64) != float64(milestones) {
		t.Fatalf("retry should push only the failed item: %v", res)
	}
	if len(jiraBodies) != milestones+1 {
		t.Fatalf("jira received %d items, want %d", len(jiraBodies), milestones+1)
	}
	_, res, _ = v.do("POST", "/api/deals/orion/integration/push", "u-il", map[string]any{"system": "servicenow", "scope": "raid"})
	if len(res["pushed"].([]any)) != 1 || snCount != 1 {
		t.Fatalf("servicenow push: %v (calls %d)", res, snCount)
	}
	_, view, _ := v.do("GET", "/api/deals/orion/integration", "u-il", nil)
	if len(view["pushes"].([]any)) != milestones+2 {
		t.Fatalf("pushes not recorded: %d", len(view["pushes"].([]any)))
	}
}
