package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/llm"
	"github.com/zensar/accreta/internal/seed"
	"github.com/zensar/accreta/internal/store"
)

// Extraction evaluation on data rooms the system has never seen.
//
// A data-room directory holds one sub-directory per case. Each case holds the
// documents to ingest (any format the ingester reads) and an expected.json
// written by a diligence expert:
//
//	{"expected": [{"id": "tenancy", "domain": "hosting", "keywords": ["single-tenant"]}, ...]}
//
// A finding matches an expected issue when its domain agrees (if one is given)
// and every keyword appears in its title or claim, ignoring case. Each
// expected issue is matched at most once.

type ExpectedIssue struct {
	ID       string   `json:"id"`
	Domain   string   `json:"domain,omitempty"`
	Keywords []string `json:"keywords"`
}

type ExtractionCase struct {
	Name     string
	Files    map[string]string
	Expected []ExpectedIssue
}

type CaseResult struct {
	Case      string   `json:"case"`
	Findings  int      `json:"findings"`
	Matched   int      `json:"matched"`
	Expected  int      `json:"expected"`
	Missed    []string `json:"missed"`
	Extra     []string `json:"extra"` // findings that matched nothing expected
	Dropped   int      `json:"dropped"`
	QuoteFail int      `json:"quoteFail"` // proposals dropped because the quote was not in the source
	Calls     int      `json:"calls"`
	Error     string   `json:"error,omitempty"`
}

type ExtractionReport struct {
	RanAt     time.Time    `json:"ranAt"`
	Model     string       `json:"model"`
	Cases     []CaseResult `json:"cases"`
	Precision float64      `json:"precision"`
	Recall    float64      `json:"recall"`
	// QuoteFailRate is the share of model proposals whose quote was not found:
	// a direct measure of how often the model invents its evidence.
	QuoteFailRate float64 `json:"quoteFailRate"`
}

// LoadCases reads a data-room directory.
func LoadCases(dir string) ([]ExtractionCase, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []ExtractionCase
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c := ExtractionCase{Name: e.Name(), Files: map[string]string{}}
		root := filepath.Join(dir, e.Name())
		b, err := os.ReadFile(filepath.Join(root, "expected.json"))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		var exp struct {
			Expected []ExpectedIssue `json:"expected"`
		}
		if err := json.Unmarshal(b, &exp); err != nil {
			return nil, fmt.Errorf("%s/expected.json: %w", e.Name(), err)
		}
		c.Expected = exp.Expected
		files, _ := os.ReadDir(root)
		for _, f := range files {
			if f.IsDir() || f.Name() == "expected.json" || strings.HasPrefix(f.Name(), ".") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(root, f.Name()))
			if err != nil {
				return nil, err
			}
			c.Files[f.Name()] = string(raw)
		}
		if len(c.Files) == 0 {
			return nil, fmt.Errorf("%s: no documents", e.Name())
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no case directories", dir)
	}
	return out, nil
}

// RunExtraction ingests each case into a fresh sandbox deal and runs the
// extraction agent with the given model. Nothing touches the live store.
func RunExtraction(cases []ExtractionCase, model llm.Client) ExtractionReport {
	rep := ExtractionReport{RanAt: time.Now().UTC(), Cases: []CaseResult{}}
	if model != nil {
		rep.Model = model.Name()
	}
	totalFindings, totalMatchedF, totalExpected, totalMatchedE, proposals, quoteFails := 0, 0, 0, 0, 0, 0
	for _, c := range cases {
		cr := runCase(c, model)
		rep.Cases = append(rep.Cases, cr)
		totalFindings += cr.Findings
		totalMatchedF += cr.Findings - len(cr.Extra)
		totalExpected += cr.Expected
		totalMatchedE += cr.Matched
		proposals += cr.Findings + cr.Dropped
		quoteFails += cr.QuoteFail
	}
	rep.Precision = ratio(totalMatchedF, totalFindings)
	rep.Recall = ratio(totalMatchedE, totalExpected)
	rep.QuoteFailRate = ratio(quoteFails, proposals)
	return rep
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(int(float64(a)/float64(b)*1000+0.5)) / 1000
}

func runCase(c ExtractionCase, model llm.Client) CaseResult {
	cr := CaseResult{Case: c.Name, Expected: len(c.Expected), Missed: []string{}, Extra: []string{}}
	s := store.New("")
	e := agents.New(s, nil, 0) // seed without the model so no seeded mandate is sent to it
	seed.Load(s, e)
	e.LLM = model
	// A sandbox tenant records terms so the run works under ACCRETA_ENV=production too.
	s.Write(func(st *store.State) {
		if st.Tenant != nil {
			st.Tenant.ModelTerms = &domain.ModelTerms{Provider: "evaluation sandbox", NoTraining: true, ZeroRetention: true, DocumentRef: "eval", EffectiveDate: "2026-01-01"}
		}
	})
	id := seed.CreateDeal(s, e, "u-dl", seed.NewDealInput{Codename: "EVAL", Name: "Extraction evaluation", Target: "Unseen target " + c.Name, BudgetUSD: 1000})
	names := make([]string, 0, len(c.Files))
	for n := range c.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if _, err := e.AddEvidence(id, "u-dl", n, c.Files[n], "eval", "target", "confidential"); err != nil {
			cr.Error = n + ": " + err.Error()
			return cr
		}
	}
	res, err := e.ExtractFindings(id, "u-dl", false)
	if err != nil {
		cr.Error = err.Error()
		return cr
	}
	cr.Calls, cr.Dropped = res.Calls, len(res.Dropped)
	for _, d := range res.Dropped {
		if strings.HasPrefix(d.Reason, "quote") {
			cr.QuoteFail++
		}
	}
	var found []*domain.Finding
	s.Read(func(st *store.State) {
		for _, fid := range res.Accepted {
			if f := st.Deal(id).FindingByID(fid); f != nil {
				found = append(found, f)
			}
		}
	})
	cr.Findings = len(found)
	used := map[int]bool{}
	for _, f := range found {
		text := strings.ToLower(f.Title + " " + f.Claim)
		hit := false
		for i, x := range c.Expected {
			if used[i] || (x.Domain != "" && x.Domain != f.Domain) {
				continue
			}
			all := len(x.Keywords) > 0
			for _, k := range x.Keywords {
				all = all && strings.Contains(text, strings.ToLower(k))
			}
			if all {
				used[i], hit = true, true
				break
			}
		}
		if !hit {
			cr.Extra = append(cr.Extra, f.Title)
		}
	}
	cr.Matched = len(used)
	for i, x := range c.Expected {
		if !used[i] {
			cr.Missed = append(cr.Missed, x.ID)
		}
	}
	return cr
}
