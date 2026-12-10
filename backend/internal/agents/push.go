package agents

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
	"github.com/zensar/accreta/internal/trackers"
)

// TrackerStatus tells the UI which trackers it can push to.
type TrackerStatus struct {
	System     string `json:"system"`
	Configured bool   `json:"configured"`
	Target     string `json:"target,omitempty"`
}

func TrackersConfigured() []TrackerStatus {
	cfg := trackers.FromEnv()
	var out []TrackerStatus
	for _, sys := range []string{"jira", "servicenow"} {
		c, ok := cfg[sys]
		ts := TrackerStatus{System: sys, Configured: ok}
		if ok {
			ts.Target = c.Target()
		}
		out = append(out, ts)
	}
	return out
}

type PushInput struct {
	System string `json:"system"` // jira | servicenow
	Scope  string `json:"scope"`  // milestones | raid | all
}

type PushResult struct {
	Pushed  []*domain.Push `json:"pushed"`
	Skipped int            `json:"skipped"` // already in that tracker
	Failed  []string       `json:"failed"`
}

type pushItem struct {
	id   string
	item trackers.Item
}

// PushToTracker creates one tracker item per blueprint milestone and/or open
// RAID item not already sent to that tracker. A person starts it; the calls
// run outside the store lock, and each success is recorded so a retry never
// creates a duplicate.
func (e *Engine) PushToTracker(dealID, userID string, in PushInput) (*PushResult, error) {
	cfg, ok := trackers.FromEnv()[in.System]
	if !ok {
		return nil, fmt.Errorf("%w: %s is not configured on this server (see README → Configuration: JIRA_* or SERVICENOW_* settings)", ErrConflict, in.System)
	}
	if in.Scope == "" {
		in.Scope = "all"
	}
	if !contains([]string{"milestones", "raid", "all"}, in.Scope) {
		return nil, fmt.Errorf("%w: scope must be milestones, raid or all", ErrConflict)
	}
	e.pushMu.Lock() // one push at a time, so two clicks cannot create duplicates
	defer e.pushMu.Unlock()

	res := &PushResult{Pushed: []*domain.Push{}, Failed: []string{}}
	var todo []pushItem
	var userName string
	var err error
	e.S.Read(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		userName = u.Name
		done := map[string]bool{}
		if d.Integration != nil {
			for _, p := range d.Integration.Pushes {
				if p.System == in.System {
					done[p.ItemID] = true
				}
			}
		}
		code := d.Deal.Codename // the codename, never the target's name, goes into labels and titles
		label := []string{"accreta", strings.ToLower(code)}
		if in.Scope != "raid" {
			if d.Blueprint == nil || d.Blueprint.Status != "baselined" {
				err = fmt.Errorf("%w: baseline the integration blueprint before pushing its milestones", ErrConflict)
				return
			}
			for _, w := range d.Blueprint.Workstreams {
				for i, m := range w.Milestones {
					id := fmt.Sprintf("%s#%d", w.ID, i)
					if done[id] {
						res.Skipped++
						continue
					}
					todo = append(todo, pushItem{id, trackers.Item{Ref: code + "/" + id,
						Summary:     fmt.Sprintf("[%s] %s: %s", code, w.Name, m.Name),
						Description: fmt.Sprintf("Integration milestone, week %d after close.\nWorkstream objective: %s\nWorkstream lead: %s", m.Week, w.Objective, w.Lead),
						Labels:      append(append([]string{}, label...), "milestone")}})
				}
			}
		}
		if in.Scope != "milestones" && d.Integration != nil {
			for _, r := range d.Integration.Raid {
				if r.Status == "closed" {
					continue
				}
				if done[r.ID] {
					res.Skipped++
					continue
				}
				desc := fmt.Sprintf("RAID %s, %s severity, %s.", r.Type, r.Severity, r.Status)
				if r.Detail != "" {
					desc += "\n" + r.Detail
				}
				if r.Owner != "" {
					desc += "\nOwner: " + r.Owner
				}
				if r.Due != "" {
					desc += "\nDue: " + r.Due
				}
				todo = append(todo, pushItem{r.ID, trackers.Item{Ref: code + "/" + r.ID, Summary: fmt.Sprintf("[%s] %s: %s", code, r.Type, r.Title),
					Description: desc, Labels: append(append([]string{}, label...), "raid", r.Type)}})
			}
		}
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(todo, func(i, j int) bool { return todo[i].id < todo[j].id })
	for _, t := range todo {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		r, cerr := cfg.Create(ctx, t.item)
		cancel()
		if cerr != nil {
			res.Failed = append(res.Failed, t.id+": "+cerr.Error())
			continue
		}
		res.Pushed = append(res.Pushed, &domain.Push{ItemID: t.id, System: in.System, Key: r.Key, URL: r.URL, PushedBy: userName, PushedAt: time.Now().UTC()})
	}
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			return
		}
		in2 := ensureIntegration(d)
		in2.Pushes = append(in2.Pushes, res.Pushed...)
		e.S.AuditLocked(st, userName, "user", "tracker.push", dealID, in.System,
			fmt.Sprintf("%d created in %s, %d already there, %d failed", len(res.Pushed), cfg.Target(), res.Skipped, len(res.Failed)))
	})
	return res, nil
}
