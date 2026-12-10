package eval

import "testing"

func TestHarnessMeetsGate2(t *testing.T) {
	r := Run()
	for _, c := range r.Checks {
		t.Logf("%-40s %-8s target %-8s pass=%v (%s)", c.Name, c.Display, c.Target, c.Pass, c.Evidence)
	}
	if len(r.Missed) > 0 {
		t.Logf("missed: %v", r.Missed)
	}
	if len(r.Unexpected) > 0 {
		t.Logf("unexpected: %v", r.Unexpected)
	}
	if !r.Pass {
		t.Fatal("evaluation harness below Gate 2 thresholds")
	}
}
