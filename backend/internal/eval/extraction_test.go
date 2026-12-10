package eval

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/zensar/accreta/internal/llm"
)

// scriptedModel answers like a model would: it finds chunk IDs in the prompt
// and proposes findings, one of them with an invented quote.
type scriptedModel struct{ calls int }

func (m *scriptedModel) Name() string  { return "anthropic:scripted" }
func (m *scriptedModel) Model() string { return "claude-sonnet-5-5" }

var chunkRe = regexp.MustCompile(`<chunk id="([^"]+)" anchor="[^"]*">\n([^<]*)`)

func (m *scriptedModel) Complete(_ context.Context, system, prompt string) (llm.Reply, error) {
	m.calls++
	type item map[string]any
	var out []item
	for _, c := range chunkRe.FindAllStringSubmatch(prompt, -1) {
		id, text := c[1], c[2]
		if strings.Contains(text, "single-tenant stack") {
			out = append(out, item{"title": "Single-tenant hosting: 63 dedicated stacks", "claim": "Each customer runs on its own stack, so upgrades take six weeks and hosting cost scales per customer.", "domain": "hosting", "severity": "high", "lever": "price", "costLow": 2, "costHigh": 5, "chunkId": id, "quote": "dedicated single-tenant stack"})
		}
		if strings.Contains(text, "Struts 2.3") {
			out = append(out, item{"title": "Apache Struts 2.3 is end of life", "claim": "The route engine depends on Struts 2.3, unsupported since 2019.", "domain": "architecture", "severity": "high", "lever": "integration", "chunkId": id, "quote": "Apache Struts 2.3, which reached end of life in 2019"})
		}
		if strings.Contains(text, "not encrypted") {
			out = append(out, item{"title": "Reporting database not encrypted at rest", "claim": "Customer shipment data is copied nightly to an unencrypted database.", "domain": "cyber", "severity": "high", "lever": "condition", "chunkId": id, "quote": "The reporting database is not encrypted at rest."})
			// an invented quote: must be dropped
			out = append(out, item{"title": "No backups of the reporting database", "claim": "Backups are not taken.", "domain": "cyber", "severity": "medium", "chunkId": id, "quote": "No backups are taken of the reporting database"})
		}
	}
	b, _ := json.Marshal(map[string]any{"findings": out})
	return llm.Reply{Text: "```json\n" + string(b) + "\n```", Model: "claude-sonnet-5-5", InputTokens: 2000, OutputTokens: 400}, nil
}

func TestExtractionEvalOnUnseenDataRoom(t *testing.T) {
	cases, err := LoadCases("../../eval/extraction-sample")
	if err != nil {
		t.Fatal(err)
	}
	m := &scriptedModel{}
	rep := RunExtraction(cases, m)
	c := rep.Cases[0]
	if c.Error != "" {
		t.Fatal(c.Error)
	}
	if m.calls == 0 || c.Calls != m.calls {
		t.Fatalf("calls: model %d, reported %d", m.calls, c.Calls)
	}
	// 3 real findings kept, the invented quote dropped, key-person missed
	if c.Findings != 3 || c.Matched != 3 || c.QuoteFail != 1 {
		t.Fatalf("case result: %+v", c)
	}
	if rep.Precision != 1 || rep.Recall != 0.75 || rep.QuoteFailRate != 0.25 {
		t.Fatalf("report: precision %v recall %v quote-fail %v", rep.Precision, rep.Recall, rep.QuoteFailRate)
	}
	if len(c.Missed) != 1 || c.Missed[0] != "key-person risk on route engine" {
		t.Fatalf("missed: %v", c.Missed)
	}
}
