package api

import (
	"fmt"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/export"
	"github.com/zensar/accreta/internal/store"
)

// bidModelXLSX writes the synergy case and price adjustments as a working
// spreadsheet: the discount rate is an input cell and every PV and total is a
// formula, so the deal team can change assumptions in Excel.
func bidModelXLSX(d *store.DealData) []byte {
	const years = 5
	v := agents.BuildNPV(d, 0.10, years)
	col := func(i int) string { return string(rune('A' + i)) }
	header := []string{"Item", "Kind", "Category", "Status", "Run-rate ($M/yr)", "Start (month)", "Ramp (months)"}
	for y := 1; y <= years; y++ {
		header = append(header, fmt.Sprintf("Year %d ($M)", y))
	}
	header = append(header, "One-off cost ($M)", "PV ($M)")
	yc0 := 7               // column index of Year 1
	oneOffC := yc0 + years // one-off column
	pvC := oneOffC + 1     // PV column
	rows := [][]any{
		{"Discount rate", "input", "", "", 0.10, nil, nil},
		{"Approved totals", "", "", map[bool]string{true: "approved", false: "not yet approved"}[v.Approved]},
		{"Synergy lines"},
	}
	first := len(rows) + 2 // spreadsheet row of the first line (header is row 1)
	for _, l := range v.Lines {
		r := len(rows) + 2
		row := []any{l.Name, l.Kind, l.Category, l.Status, l.RunRate, l.StartMonth, l.RampMonths}
		for _, x := range l.Years {
			row = append(row, x)
		}
		row = append(row, l.OneOff, export.Formula(fmt.Sprintf("NPV($E$2,%s%d:%s%d)-%s%d", col(yc0), r, col(yc0+years-1), r, col(oneOffC), r)))
		rows = append(rows, row)
	}
	last := len(rows) + 1
	sum := func(c string) export.Formula {
		if len(v.Lines) == 0 {
			return export.Formula("0")
		}
		return export.Formula(fmt.Sprintf("SUM(%s%d:%s%d)", c, first, c, last))
	}
	tot := []any{"Net synergies", "", "", "", sum("E"), nil, nil}
	for y := 0; y < years; y++ {
		tot = append(tot, sum(col(yc0+y)))
	}
	tot = append(tot, sum(col(oneOffC)), sum(col(pvC)))
	rows = append(rows, tot)
	npvRow := len(rows) + 1

	rows = append(rows, []any{}, []any{"Price adjustments from approved findings", "lever", "workstream", "status", "Low ($M)", "High ($M)", "Mid ($M)"})
	pf := len(rows) + 2
	for _, f := range d.Findings {
		if f.Status != "approved" || agents.Restricted(f.Label) || (f.Lever != "price" && f.Lever != "escrow") || f.CostHigh <= 0 {
			continue
		}
		r := len(rows) + 2
		rows = append(rows, []any{f.ID + " " + f.Title, f.Lever, f.Domain, f.Status, f.CostLow, f.CostHigh, export.Formula(fmt.Sprintf("(E%d+F%d)/2", r, r))})
	}
	pl := len(rows) + 1
	adj := export.Formula("0")
	if pl >= pf {
		adj = export.Formula(fmt.Sprintf("SUM(G%d:G%d)", pf, pl))
	}
	rows = append(rows, []any{"Total price-relevant findings (mid)", "", "", "", nil, nil, adj})
	adjRow := len(rows) + 1
	rows = append(rows, []any{}, []any{"Synergy NPV less price-relevant findings ($M)", "", "", "", export.Formula(fmt.Sprintf("%s%d-G%d", col(pvC), npvRow, adjRow))},
		[]any{"Decision support only: people set the price. Revenue lines count contribution margin. Year values ramp each line from its start month to full run-rate."})
	return export.XLSX("Bid model", header, rows)
}
