package api

import (
	"archive/zip"
	"bytes"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

const adviserCSV = `workstream,title,detail,severity,lever,low,high,reference
qoe,Recurring revenue overstated,Two multi-year licences recognised up front in FY24,high,price,2.5,4,QoE §3.2
legal,Change-of-control clause in top customer contract,Customer may terminate on change of control,medium,condition,0,0,Legal DD p.14
marketing,Brand refresh needed,Logo is dated,low,none,0,0,
`

func TestAdviserFindingsJoinTheWholeDealView(t *testing.T) {
	v := newEnv(t, "demo")
	in := map[string]any{"report": "QoE and legal DD", "adviser": "Northgate Advisory LLP", "csv": adviserCSV}
	if code, _, _ := v.do("POST", "/api/deals/orion/adviser-findings", "u-rev", in); code != 403 {
		t.Fatalf("reviewer imported adviser findings: %d", code)
	}
	code, res, _ := v.do("POST", "/api/deals/orion/adviser-findings", "u-dl", in)
	if code != 200 {
		t.Fatalf("import: %d %v", code, res)
	}
	imported := res["imported"].([]any)
	if len(imported) != 2 || len(res["skipped"].([]any)) != 1 || !strings.Contains(res["skipped"].([]any)[0].(string), "row 4") {
		t.Fatalf("import result: %v", res)
	}
	if code, _, _ := v.do("POST", "/api/deals/orion/adviser-findings", "u-dl", in); code != 409 {
		t.Fatalf("same report imported twice: %d", code)
	}
	qoe := imported[0].(string)
	var f *domain.Finding
	v.s.Read(func(st *store.State) { f = st.Deal("orion").FindingByID(qoe) })
	if f.Domain != "qoe" || f.Status != "verified" || f.Evidence[0].Anchor != "row 2" || f.CostHigh != 4 {
		t.Fatalf("finding: %+v", f)
	}
	if code, m, _ := v.do("POST", "/api/deals/orion/findings/"+qoe+"/action", "u-dl", map[string]string{"action": "approve"}); code != 200 {
		t.Fatalf("approve: %d %v", code, m)
	}
	v.do("POST", "/api/deals/orion/memo", "u-dl", nil)
	_, _, body := v.do("GET", "/api/deals/orion/memo", "u-dl", nil)
	if !strings.Contains(string(body), "Whole-deal view") || !strings.Contains(string(body), "Recurring revenue overstated") {
		t.Fatalf("memo lacks the whole-deal view: %s", body)
	}
	if strings.Contains(string(body), "Change-of-control") {
		t.Fatal("unapproved adviser finding reached the memo")
	}
}

func TestRevenueSynergyAndNPV(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	line := map[string]any{"name": "Cross-sell analytics to acquirer customers", "kind": "revenue", "revenue": 10.0, "margin": 0.3, "rationale": "8% attach on 400 shared accounts"}
	if code, _, _ := v.do("POST", "/api/deals/orion/synergies", "u-dl", line); code != 409 {
		t.Fatalf("revenue line without its basis accepted: %d", code)
	}
	line["evidence"] = "Customer overlap analysis, CIM p.31"
	line["costToAchieve"] = 0.5
	code, l, _ := v.do("POST", "/api/deals/orion/synergies", "u-dl", line)
	if code != 200 || l["runRate"].(float64) != 3 {
		t.Fatalf("revenue line: %d %v", code, l)
	}
	_, npv, _ := v.do("GET", "/api/deals/orion/npv?rate=0&years=3", "u-dl", nil)
	var got map[string]any
	for _, x := range npv["lines"].([]any) {
		if x.(map[string]any)["id"] == l["id"] {
			got = x.(map[string]any)
		}
	}
	ys := got["years"].([]any)
	// $3M/yr ramping over 24 months from close: 3/12·Σm/24 for m=1..12, 13..24, then full
	want := []float64{0.8125, 2.3125, 3}
	for i, w := range want {
		if math.Abs(ys[i].(float64)-w) > 1e-4 {
			t.Fatalf("year %d = %v, want %v", i+1, ys[i], w)
		}
	}
	if math.Abs(got["pv"].(float64)-(0.8125+2.3125+3-0.5)) > 1e-4 {
		t.Fatalf("pv at 0%% = %v", got["pv"])
	}
	_, npv10, _ := v.do("GET", "/api/deals/orion/npv?rate=0.1&years=3", "u-dl", nil)
	if npv10["npv"].(float64) >= npv["npv"].(float64) {
		t.Fatal("discounting did not lower the NPV")
	}

	// the bid model is a gated export with live formulas
	var g *domain.ExportGrant
	v.s.Read(func(st *store.State) {
		g = &domain.ExportGrant{ID: "x", DealID: "orion", Kind: "bid_model_xlsx"}
		_, _, b := buildExport(st, g)
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		for _, zf := range zr.File {
			if zf.Name == "xl/worksheets/sheet1.xml" {
				rc, _ := zf.Open()
				x, _ := io.ReadAll(rc)
				if !strings.Contains(string(x), "<f>NPV($E$2,") || !strings.Contains(string(x), "Cross-sell analytics") {
					t.Fatalf("bid model sheet lacks NPV formulas: %.400s", x)
				}
			}
		}
	})
}

func TestLookbackCalibratesTheValueModel(t *testing.T) {
	v := newEnv(t, "demo")
	v.runOrion()
	// three lines in one category, locked 20 months ago, realised at 60–80% of target 14 months in
	cat := ""
	n := 0
	lockedAt := time.Now().UTC().AddDate(0, -20, 0)
	month := lockedAt.AddDate(0, 14, 0).Format("2006-01")
	ratios := []float64{0.6, 0.7, 0.8}
	var factorBefore float64
	v.s.Write(func(st *store.State) {
		d := st.Deal("orion")
		counts := map[string]int{}
		for _, l := range d.Value.Synergies {
			counts[l.Category]++
		}
		for c, k := range counts {
			if k >= 1 && (cat == "" || k > counts[cat]) {
				cat = c
			}
		}
		for _, l := range d.Value.Synergies {
			if l.Category != cat {
				continue
			}
			if factorBefore == 0 {
				factorBefore = l.Inputs["factor"]
			}
			r := ratios[n%3]
			l.BaselineLocked, l.BaselineLockedAt, l.LockedRunRate = true, &lockedAt, l.RunRate
			l.Actuals = []domain.SynergyActual{{Month: month, RunRate: l.RunRate * r, Status: "signed_off"}}
			n++
		}
		// pad to three lines if the seed has fewer in the category
		for n < 3 {
			cp := *d.Value.Synergies[0]
			cp.ID, cp.Name, cp.Category, cp.Manual = "S-9"+string(rune('0'+n)), "extra "+string(rune('a'+n)), cat, true
			cp.BaselineLocked, cp.BaselineLockedAt, cp.LockedRunRate = true, &lockedAt, 1
			cp.Actuals = []domain.SynergyActual{{Month: month, RunRate: ratios[n], Status: "signed_off"}}
			d.Value.Synergies = append(d.Value.Synergies, &cp)
			n++
		}
	})
	_, lb, body := v.do("GET", "/api/deals/orion/lookback", "u-dl", nil)
	_ = lb
	if !strings.Contains(string(body), `"eligible":true`) || !strings.Contains(string(body), `"months":14`) {
		t.Fatalf("deal look-back: %s", body)
	}
	if code, _, _ := v.do("GET", "/api/admin/calibration", "u-dl", nil); code != 403 {
		t.Fatalf("deal lead read the cross-deal look-back: %d", code)
	}
	_, p, _ := v.do("GET", "/api/admin/calibration", "u-adm", nil)
	var cc map[string]any
	for _, x := range p["categories"].([]any) {
		if x.(map[string]any)["category"] == cat {
			cc = x.(map[string]any)
		}
	}
	if cc == nil || cc["ready"] != true || cc["proposed"].(float64) != 0.7 {
		t.Fatalf("proposal for %s: %v", cat, p["categories"])
	}
	code, c, _ := v.do("POST", "/api/admin/calibration", "u-adm", nil)
	if code != 200 || c["version"].(float64) != 1 {
		t.Fatalf("apply: %d %v", code, c)
	}
	if code, m, _ := v.do("POST", "/api/deals/orion/value/rerun", "u-dl", nil); code != 200 {
		t.Fatalf("rerun: %d %v", code, m)
	}
	v.s.Read(func(st *store.State) {
		d := st.Deal("orion")
		for _, l := range d.Value.Synergies {
			if l.Category == cat && !l.Manual {
				if l.Calibrated != 0.7 || math.Abs(l.Inputs["factor"]-math.Min(0.95, factorBefore*0.7)) > 1e-9 && !l.BaselineLocked {
					t.Fatalf("line %s not calibrated: cal %v factor %v (before %v)", l.ID, l.Calibrated, l.Inputs["factor"], factorBefore)
				}
				if !strings.Contains(l.Formula, "look-back calibration v1") {
					t.Fatalf("formula does not say it was calibrated: %s", l.Formula)
				}
			}
		}
		if !strings.Contains(d.Value.CalibrationSet, "calibration v1") {
			t.Fatalf("calibration set: %s", d.Value.CalibrationSet)
		}
	})
}
