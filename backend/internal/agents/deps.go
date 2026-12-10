package agents

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// depItem is anything in integration execution that another item can wait on.
type depItem struct {
	Kind     string // workstream | raid | day1 | tsa
	Label    string
	Finished bool
	Date     string // YYYY-MM-DD when the item has a real date (RAID due, TSA exit)
}

func depItemsLocked(d *store.DealData) map[string]depItem {
	items := map[string]depItem{}
	in := d.Integration
	if d.Blueprint != nil {
		for _, w := range d.Blueprint.Workstreams {
			done := false
			if in != nil && in.Status[w.ID] != nil {
				done = in.Status[w.ID].Status == "done"
			}
			items[w.ID] = depItem{Kind: "workstream", Label: w.Name, Finished: done}
		}
	}
	if in == nil {
		return items
	}
	for _, r := range in.Raid {
		items[r.ID] = depItem{Kind: "raid", Label: r.Title, Finished: r.Status == "closed", Date: r.Due}
	}
	for _, it := range in.Day1 {
		items[it.ID] = depItem{Kind: "day1", Label: it.Text, Finished: it.Done}
	}
	for _, t := range in.TSAs {
		items[t.ID] = depItem{Kind: "tsa", Label: t.Service + " TSA", Finished: t.Status == "exited", Date: t.ExitDate}
	}
	return items
}

// allDepsLocked returns recorded dependencies plus the workstream order the
// blueprint already defines (read-only, marked derived).
func allDepsLocked(d *store.DealData) []*domain.Dependency {
	var out []*domain.Dependency
	if d.Blueprint != nil {
		for _, w := range d.Blueprint.Workstreams {
			for _, on := range w.DependsOn {
				out = append(out, &domain.Dependency{ID: "bp:" + w.ID + ">" + on, From: w.ID, To: on, Note: "from the integration blueprint"})
			}
		}
	}
	if d.Integration != nil {
		out = append(out, d.Integration.Deps...)
	}
	return out
}

// waitingOnLocked lists the unfinished items that itemID still waits on.
func waitingOnLocked(d *store.DealData, itemID string) []string {
	items := depItemsLocked(d)
	var out []string
	for _, dep := range allDepsLocked(d) {
		if dep.From == itemID {
			if to, ok := items[dep.To]; ok && !to.Finished {
				out = append(out, dep.To)
			}
		}
	}
	sort.Strings(out)
	return out
}

func blockedErr(d *store.DealData, itemID string) error {
	w := waitingOnLocked(d, itemID)
	if len(w) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s still waits on %s — finish that first, or remove the dependency", ErrConflict, itemID, strings.Join(w, ", "))
}

// reachable reports whether target can be reached from start along "waits on" links.
func reachable(deps []*domain.Dependency, start, target string) bool {
	next := map[string][]string{}
	for _, d := range deps {
		next[d.From] = append(next[d.From], d.To)
	}
	seen := map[string]bool{}
	stack := []string{start}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == target {
			return true
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		stack = append(stack, next[n]...)
	}
	return false
}

type DepInput struct {
	From string `json:"from"`
	To   string `json:"to"`
	Note string `json:"note"`
}

// AddDependency records that From cannot finish until To has.
func (e *Engine) AddDependency(dealID, userID string, in DepInput) (*domain.Dependency, error) {
	in.From, in.To = strings.TrimSpace(in.From), strings.TrimSpace(in.To)
	if in.From == "" || in.To == "" {
		return nil, fmt.Errorf("%w: give both the waiting item and the item it waits on", ErrConflict)
	}
	if in.From == in.To {
		return nil, fmt.Errorf("%w: an item cannot wait on itself", ErrConflict)
	}
	var out *domain.Dependency
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		items := depItemsLocked(d)
		for _, id := range []string{in.From, in.To} {
			if _, ok := items[id]; !ok {
				err = fmt.Errorf("%w: %s is not a workstream, RAID item, Day-1 item or TSA in this deal", ErrNotFound, id)
				return
			}
		}
		all := allDepsLocked(d)
		for _, x := range all {
			if x.From == in.From && x.To == in.To {
				err = fmt.Errorf("%w: %s already waits on %s", ErrConflict, in.From, in.To)
				return
			}
		}
		if reachable(all, in.To, in.From) {
			err = fmt.Errorf("%w: that would make a loop — %s already waits, directly or not, on %s", ErrConflict, in.To, in.From)
			return
		}
		out = &domain.Dependency{ID: st.NextID("DEP"), From: in.From, To: in.To, Note: strings.TrimSpace(in.Note), CreatedBy: u.Name, CreatedAt: time.Now().UTC()}
		ensureIntegration(d).Deps = append(d.Integration.Deps, out)
		e.S.AuditLocked(st, u.Name, "user", "dependency.added", dealID, out.ID, in.From+" waits on "+in.To)
	})
	return out, err
}

func (e *Engine) RemoveDependency(dealID, depID, userID string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		in := ensureIntegration(d)
		for i, x := range in.Deps {
			if x.ID == depID {
				in.Deps = append(in.Deps[:i], in.Deps[i+1:]...)
				e.S.AuditLocked(st, u.Name, "user", "dependency.removed", dealID, depID, x.From+" no longer waits on "+x.To)
				return
			}
		}
		if strings.HasPrefix(depID, "bp:") {
			err = fmt.Errorf("%w: this order comes from the blueprint; change it there", ErrConflict)
			return
		}
		err = ErrNotFound
	})
	return err
}

// DepView is one dependency as the execution tab shows it.
type DepView struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	FromLabel string `json:"fromLabel"`
	FromKind  string `json:"fromKind"`
	To        string `json:"to"`
	ToLabel   string `json:"toLabel"`
	ToKind    string `json:"toKind"`
	Note      string `json:"note"`
	Derived   bool   `json:"derived"`
	// State: clear (the item waited on is finished), waiting, or clash (the
	// item waited on is due after the item that waits on it).
	State     string `json:"state"`
	CreatedBy string `json:"createdBy,omitempty"`
}

func buildDepsLocked(d *store.DealData) (views []DepView, blocked map[string][]string, clashes int) {
	items := depItemsLocked(d)
	blocked = map[string][]string{}
	views = []DepView{}
	for _, dep := range allDepsLocked(d) {
		from, okF := items[dep.From]
		to, okT := items[dep.To]
		if !okF || !okT {
			continue // an item was removed from the blueprint; keep the record but don't show it
		}
		v := DepView{ID: dep.ID, From: dep.From, FromLabel: from.Label, FromKind: from.Kind, To: dep.To, ToLabel: to.Label, ToKind: to.Kind,
			Note: dep.Note, Derived: strings.HasPrefix(dep.ID, "bp:"), CreatedBy: dep.CreatedBy, State: "clear"}
		if !to.Finished {
			v.State = "waiting"
			if !from.Finished {
				blocked[dep.From] = append(blocked[dep.From], dep.To)
			}
			if from.Date != "" && to.Date != "" && to.Date > from.Date {
				v.State = "clash"
				clashes++
			}
		}
		views = append(views, v)
	}
	sort.SliceStable(views, func(i, j int) bool {
		rank := map[string]int{"clash": 0, "waiting": 1, "clear": 2}
		return rank[views[i].State] < rank[views[j].State]
	})
	return views, blocked, clashes
}
