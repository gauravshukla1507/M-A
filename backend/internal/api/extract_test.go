package api

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/zensar/accreta/internal/llm"
	"github.com/zensar/accreta/internal/store"
)

// quotingModel proposes one finding per chunk that mentions "Struts",
// quoting the chunk, plus one with a fabricated quote.
type quotingModel struct{ calls int }

func (m *quotingModel) Name() string  { return "anthropic:quoting" }
func (m *quotingModel) Model() string { return "claude-sonnet-5-5" }

var chunkTag = regexp.MustCompile(`<chunk id="([^"]+)" anchor="[^"]*">\n([^<]*)`)

func (m *quotingModel) Complete(_ context.Context, _, prompt string) (llm.Reply, error) {
	m.calls++
	var out []map[string]any
	for _, c := range chunkTag.FindAllStringSubmatch(prompt, -1) {
		if strings.Contains(c[2], "Struts") {
			out = append(out,
				map[string]any{"title": "Apache Struts 1.x in the partner portal is end of life", "claim": "Unsupported framework on an internet-facing portal.", "domain": "architecture", "severity": "medium", "lever": "integration", "chunkId": c[1], "quote": "Apache Struts 1.3"},
				map[string]any{"title": "Partner portal stores passwords in plain text", "claim": "Invented.", "domain": "cyber", "severity": "critical", "chunkId": c[1], "quote": "passwords are stored in plain text"})
		}
	}
	b, _ := json.Marshal(map[string]any{"findings": out})
	return llm.Reply{Text: string(b), Model: "claude-sonnet-5-5", InputTokens: 3000, OutputTokens: 300}, nil
}

func TestModelExtractionKeepsOnlyQuotedFindings(t *testing.T) {
	v := newEnv(t, "demo")
	doc := "Partner portal architecture\n\nThe partner portal is built on Apache Struts 1.3 and is exposed to the internet behind a single load balancer."
	if _, err := v.e.AddEvidence("orion", "u-dl", "partner-portal-architecture.md", doc, "upload", "target", "confidential"); err != nil {
		t.Fatal(err)
	}
	if code, m, _ := v.do("POST", "/api/deals/orion/extract", "u-dl", nil); code != 409 || !strings.Contains(m["error"].(string), "hosted model") {
		t.Fatalf("extraction without a model: %d %v", code, m)
	}
	q := &quotingModel{}
	v.e.LLM = q
	if code, _, _ := v.do("POST", "/api/deals/orion/extract", "u-rev", nil); code != 403 {
		t.Fatalf("reviewer ran extraction: %d", code)
	}
	code, res, _ := v.do("POST", "/api/deals/orion/extract", "u-dl", nil)
	if code != 200 {
		t.Fatalf("extract: %d %v", code, res)
	}
	acc := res["accepted"].([]any)
	if len(acc) != 1 {
		t.Fatalf("accepted %v dropped %v", acc, res["dropped"])
	}
	dropped, _ := json.Marshal(res["dropped"])
	if !strings.Contains(string(dropped), "quote not found") {
		t.Fatalf("fabricated quote not dropped: %s", dropped)
	}
	v.s.Read(func(st *store.State) {
		d := st.Deal("orion")
		f := d.FindingByID(acc[0].(string))
		if f.Agent != "AI Extraction" || f.Verifier.State != "verified" || f.Evidence[0].Quote != "Apache Struts 1.3" {
			t.Fatalf("finding: %+v", f)
		}
		if len(d.Spend) == 0 || d.Spend[len(d.Spend)-1].Purpose != "extraction" {
			t.Fatal("extraction spend not metered")
		}
	})
	// already-read documents are skipped; force re-reads and dedupes against existing findings
	calls := q.calls
	if code, _, _ := v.do("POST", "/api/deals/orion/extract", "u-dl", nil); code != 409 {
		t.Fatalf("re-run without force: %d", code)
	}
	_, res2, _ := v.do("POST", "/api/deals/orion/extract", "u-dl", map[string]bool{"force": true})
	if q.calls <= calls || len(res2["accepted"].([]any)) != 0 {
		t.Fatalf("forced re-run should call the model and keep nothing new: %v", res2)
	}
	// an exhausted budget stops extraction before any call
	v.s.Write(func(st *store.State) { b := &st.Deal("orion").Deal.Budget; b.SpentUSD = b.LimitUSD })
	calls = q.calls
	_, res3, _ := v.do("POST", "/api/deals/orion/extract", "u-dl", map[string]bool{"force": true})
	if res3["stoppedForBudget"] != true || q.calls != calls {
		t.Fatalf("budget not respected: %v (calls %d→%d)", res3, calls, q.calls)
	}
}
