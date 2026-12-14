package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

func (v *env) mandate(dealID string) domain.Mandate {
	var m domain.Mandate
	v.s.Read(func(st *store.State) { m = *st.Deal(dealID).Deal.Mandate })
	return m
}

func questionIDs(qs []domain.Question) string {
	ids := make([]string, len(qs))
	for i, q := range qs {
		ids[i] = q.ID
	}
	return strings.Join(ids, ",")
}

func TestPriorityQuestionsAreEditable(t *testing.T) {
	v := newEnv(t, "demo")
	start := v.mandate("orion")
	if questionIDs(start.PriorityQuestions) != "Q1,Q2,Q3,Q4,Q5,Q6,Q7" {
		t.Fatalf("unexpected seeded questions: %s", questionIDs(start.PriorityQuestions))
	}

	// Reword Q2 and add a new question: Q2 keeps its ID, the new one gets Q8.
	qs := append([]domain.Question(nil), start.PriorityQuestions...)
	qs[1].Text = "  Can the platform serve our largest customers on shared infrastructure?  "
	qs = append(qs, domain.Question{Text: "Which customer contracts restrict where data may be hosted?"})
	if code, m, _ := v.do("PATCH", "/api/deals/orion/mandate", "u-dl", map[string]any{"priorityQuestions": qs}); code != 200 {
		t.Fatalf("edit questions: %d %v", code, m)
	}
	got := v.mandate("orion")
	if questionIDs(got.PriorityQuestions) != "Q1,Q2,Q3,Q4,Q5,Q6,Q7,Q8" {
		t.Fatalf("IDs after edit: %s", questionIDs(got.PriorityQuestions))
	}
	if got.PriorityQuestions[1].Text != "Can the platform serve our largest customers on shared infrastructure?" {
		t.Fatalf("Q2 text not saved (or not trimmed): %q", got.PriorityQuestions[1].Text)
	}
	if got.Version != start.Version+1 {
		t.Fatalf("edit must create a new mandate version: %d → %d", start.Version, got.Version)
	}
	audited := false
	v.s.Read(func(st *store.State) {
		for _, a := range st.Audit {
			if a.Action == "mandate.edited" && strings.Contains(a.Detail, "priority questions: 7 → 8") {
				audited = true
			}
		}
	})
	if !audited {
		t.Fatal("question edit must be written to the decision log")
	}

	// Q5 is answered by tasks in the current plan, so it cannot be removed yet.
	without := func(id string) []domain.Question {
		var out []domain.Question
		for _, q := range v.mandate("orion").PriorityQuestions {
			if q.ID != id {
				out = append(out, q)
			}
		}
		return out
	}
	code, m, _ := v.do("PATCH", "/api/deals/orion/mandate", "u-dl", map[string]any{"priorityQuestions": without("Q5")})
	if code != 409 || !strings.Contains(fmt.Sprint(m["error"]), "Q5 is answered by") {
		t.Fatalf("removing a question that plan tasks answer must be refused, got %d %v", code, m)
	}
	var q5Tasks []string
	v.s.Read(func(st *store.State) {
		for _, tk := range st.Deal("orion").Deal.Plan.Tasks {
			if tk.QuestionID == "Q5" {
				q5Tasks = append(q5Tasks, tk.ID)
			}
		}
	})
	for _, id := range q5Tasks {
		if code, _, _ := v.do("PATCH", "/api/deals/orion/plan/tasks/"+id, "u-dl", map[string]any{"remove": true}); code != 200 {
			t.Fatalf("remove task %s: %d", id, code)
		}
	}
	if code, m, _ := v.do("PATCH", "/api/deals/orion/mandate", "u-dl", map[string]any{"priorityQuestions": without("Q5")}); code != 200 {
		t.Fatalf("Q5 should be removable once its tasks are removed: %d %v", code, m)
	}

	// Removing the newest question and adding another never reuses its ID.
	qs = append(without("Q8"), domain.Question{Text: "Who owns the customer-specific hosting contracts?"})
	if code, m, _ := v.do("PATCH", "/api/deals/orion/mandate", "u-dl", map[string]any{"priorityQuestions": qs}); code != 200 {
		t.Fatalf("replace Q8: %d %v", code, m)
	}
	if ids := questionIDs(v.mandate("orion").PriorityQuestions); ids != "Q1,Q2,Q3,Q4,Q6,Q7,Q9" {
		t.Fatalf("a removed question's ID must not be reused: %s", ids)
	}

	// Invalid input is refused with 400.
	for name, body := range map[string][]domain.Question{
		"empty list": {},
		"blank text": {{ID: "Q1", Text: "   "}},
		"duplicate":  {{ID: "Q1", Text: "a"}, {ID: "Q1", Text: "b"}},
		"too long":   {{ID: "Q1", Text: strings.Repeat("x", 301)}},
	} {
		if code, _, _ := v.do("PATCH", "/api/deals/orion/mandate", "u-dl", map[string]any{"priorityQuestions": body}); code != 400 {
			t.Fatalf("%s: expected 400, got %d", name, code)
		}
	}

	// Re-structuring the thesis keeps the team's questions (same playbook).
	var thesis string
	v.s.Read(func(st *store.State) { thesis = st.Deal("orion").Deal.Thesis })
	if code, _, _ := v.do("PUT", "/api/deals/orion/mandate", "u-dl", map[string]any{"thesis": thesis}); code != 200 {
		t.Fatalf("re-structure: %d", code)
	}
	if ids := questionIDs(v.mandate("orion").PriorityQuestions); ids != "Q1,Q2,Q3,Q4,Q6,Q7,Q9" {
		t.Fatalf("re-structuring the thesis must keep edited questions: %s", ids)
	}
}

func TestMandateEditsRequireDealMembership(t *testing.T) {
	v := newEnv(t, "demo")
	v.s.Write(func(st *store.State) {
		d := st.Deal("orion")
		var keep []string
		for _, m := range d.Deal.Members {
			if m != "u-rev" {
				keep = append(keep, m)
			}
		}
		d.Deal.Members = keep
	})
	before := v.mandate("orion")
	body := map[string]any{"priorityQuestions": []domain.Question{{ID: "Q1", Text: "Rewritten by an outsider"}}}
	if code, _, _ := v.do("PATCH", "/api/deals/orion/mandate", "u-rev", body); code != 404 {
		t.Fatalf("a non-member must not edit the mandate, got %d", code)
	}
	if after := v.mandate("orion"); after.Version != before.Version {
		t.Fatal("a refused edit must not change the mandate")
	}
}
