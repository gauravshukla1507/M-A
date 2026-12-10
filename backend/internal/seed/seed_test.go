package seed

import (
	"strings"
	"testing"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/store"
)

// TestOrionPipeline runs the PRD section 22 storyboard end to end on the seeded deal.
func TestOrionPipeline(t *testing.T) {
	s := store.New("")
	e := agents.New(s, nil, 0)
	Load(s, e)

	var planGate string
	s.Read(func(st *store.State) {
		for _, g := range st.Gates {
			if g.DealID == "orion" && g.Kind == "plan" && g.Status == "pending" {
				planGate = g.ID
			}
		}
	})
	if planGate == "" {
		t.Fatal("expected a pending plan gate for ORION")
	}
	if err := e.Start("orion", "u-tdl"); err == nil {
		t.Fatal("tasks must not execute before plan approval")
	}
	if err := e.Decide(planGate, "u-il", "approved", ""); err != agents.ErrForbidden {
		t.Fatalf("integration lead must not approve the plan, got %v", err)
	}
	if err := e.Decide(planGate, "u-dl", "approved", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.Start("orion", "u-tdl"); err != nil {
		t.Fatal(err)
	}

	s.Read(func(st *store.State) {
		d := st.Deal("orion")
		if d.Deal.RunState != "awaiting_decision" {
			t.Errorf("run should wait for the scenario gate, got %s", d.Deal.RunState)
		}
		var tenancy bool
		for _, f := range d.Findings {
			if strings.HasPrefix(f.Title, "Hosting is per-customer") {
				tenancy = true
				if f.Verifier.State != "verified" || f.Verifier.Round != 2 {
					t.Errorf("tenancy finding should be verified in round 2 after a challenge, got %s/%d", f.Verifier.State, f.Verifier.Round)
				}
				against := 0
				for _, l := range f.Evidence {
					if !l.Supports {
						against++
					}
				}
				if against != 1 {
					t.Errorf("tenancy finding should cite the contradicting CIM passage")
				}
			}
			if len(f.Evidence) == 0 {
				t.Errorf("%s has no evidence", f.ID)
			}
		}
		if !tenancy {
			t.Error("tenancy contradiction not detected")
		}
		if len(d.Findings) < 12 {
			t.Errorf("expected at least 12 findings, got %d", len(d.Findings))
		}
		quarantined := 0
		for _, ev := range d.Evidence {
			if ev.Status == "quarantined" {
				quarantined++
			}
		}
		if quarantined != 1 {
			t.Errorf("expected the injected document to be quarantined, got %d", quarantined)
		}
		if d.Value == nil || d.Value.RecommendedID != "coexist_consolidate" {
			t.Errorf("expected coexist_consolidate to be recommended")
		}
		if d.Value.Deviation > -0.25 {
			t.Errorf("hosting re-size should push synergy >25%% below mandate, got %.2f", d.Value.Deviation)
		}
	})

	if _, err := e.ChooseScenario("orion", "u-cfo", "coexist_consolidate"); err != nil {
		t.Fatal(err)
	}
	s.Read(func(st *store.State) {
		d := st.Deal("orion")
		if d.Blueprint == nil || len(d.Blueprint.Workstreams) < 6 {
			t.Error("blueprint should be drafted after the scenario decision")
		}
		if d.Deal.RunState != "complete" {
			t.Errorf("run should complete, got %s", d.Deal.RunState)
		}
	})
	if ok, at, _ := s.VerifyChain(); !ok {
		t.Fatalf("audit chain broken at %d", at)
	}
}
