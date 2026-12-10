package agents

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// Notifier turns new gates, SLA breaches and escalations into in-app notifications
// and, when NOTIFY_WEBHOOK_URL is set, posts them to a Teams/Slack-compatible
// incoming webhook ({"text": …}). It also runs the retention job.
type Notifier struct {
	E       *Engine
	Webhook string
	BaseURL string
	http    *http.Client
}

func NewNotifier(e *Engine) *Notifier {
	return &Notifier{E: e, Webhook: os.Getenv("NOTIFY_WEBHOOK_URL"), BaseURL: os.Getenv("PUBLIC_APP_URL"), http: &http.Client{Timeout: 8 * time.Second}}
}

func (n *Notifier) Run(every time.Duration) {
	for range time.Tick(every) {
		n.Tick(time.Now())
	}
}

// Tick is exported for tests.
func (n *Notifier) Tick(now time.Time) {
	var outbound []string
	var shred []string
	n.E.S.Write(func(st *store.State) {
		for _, g := range st.Gates {
			if g.Status != "pending" {
				continue
			}
			link := "/decisions"
			if g.DealID != "" {
				link = "/deals/" + g.DealID + "/decisions"
			}
			if !g.Notified {
				g.Notified = true
				st.Notifications = append(st.Notifications, &domain.Notification{ID: st.NextID("N"), DealID: g.DealID, Roles: g.RequiredRole, Kind: "gate",
					Title: fmt.Sprintf("%s · decision needed", g.Codename), Body: g.Title, Link: link, CreatedAt: now})
				outbound = append(outbound, fmt.Sprintf("Accreta · %s — decision needed: %s (SLA %dh)", g.Codename, g.Title, g.SLAHours))
			}
			if !g.SLAReminded && now.Sub(g.CreatedAt) > time.Duration(g.SLAHours)*time.Hour {
				g.SLAReminded = true
				st.Notifications = append(st.Notifications, &domain.Notification{ID: st.NextID("N"), DealID: g.DealID, Roles: g.RequiredRole, Kind: "sla",
					Title: fmt.Sprintf("%s · overdue", g.Codename), Body: fmt.Sprintf("%s has passed its %dh SLA", g.Title, g.SLAHours), Link: link, CreatedAt: now})
				n.E.S.EmitLocked(st, g.DealID, AgentConductor, "SLAReminder", fmt.Sprintf("Reminder: %q is past its %dh SLA", g.Title, g.SLAHours), "", g.ID)
				outbound = append(outbound, fmt.Sprintf("Accreta · %s — OVERDUE: %s (SLA %dh)", g.Codename, g.Title, g.SLAHours))
			}
		}
		for id, d := range st.Deals {
			if d.Deal.DeletionDueAt != nil && !d.Deal.LegalHold && now.After(*d.Deal.DeletionDueAt) {
				shred = append(shred, id)
			}
		}
		if len(st.Notifications) > 1000 {
			st.Notifications = st.Notifications[len(st.Notifications)-1000:]
		}
	})
	for _, id := range shred {
		if c, err := n.E.Shred(id, "system", "retention policy"); err == nil {
			outbound = append(outbound, fmt.Sprintf("Accreta · %s crypto-shredded under retention policy (certificate %s)", c.Codename, c.ID))
		}
	}
	for _, msg := range outbound {
		n.post(msg)
	}
}

func (n *Notifier) post(text string) {
	if n.Webhook == "" {
		return
	}
	if n.BaseURL != "" {
		text += " — " + n.BaseURL
	}
	b, _ := json.Marshal(map[string]string{"text": text})
	go func() {
		resp, err := n.http.Post(n.Webhook, "application/json", bytes.NewReader(b))
		if err != nil {
			log.Printf("notify: webhook failed: %v", err)
			return
		}
		resp.Body.Close()
	}()
}

// NotificationsFor returns the newest notifications addressed to the user's role.
func NotificationsFor(st *store.State, u *domain.User) (out []*domain.Notification, unread int) {
	for i := len(st.Notifications) - 1; i >= 0 && len(out) < 50; i-- {
		x := st.Notifications[i]
		if !roleIn(u.Role, x.Roles) {
			continue
		}
		if x.DealID != "" {
			d := st.Deal(x.DealID)
			if d == nil || (u.Role != domain.RoleAdmin && !contains(d.Deal.Members, u.ID)) {
				continue
			}
		}
		out = append(out, x)
		if !contains(x.ReadBy, u.ID) {
			unread++
		}
	}
	return
}

func roleIn(r domain.Role, rs []domain.Role) bool {
	if len(rs) == 0 {
		return true
	}
	for _, x := range rs {
		if x == r {
			return true
		}
	}
	return false
}

func MarkRead(st *store.State, u *domain.User, id string) {
	for _, x := range st.Notifications {
		if (id == "" || x.ID == id) && roleIn(u.Role, x.Roles) && !contains(x.ReadBy, u.ID) {
			x.ReadBy = append(x.ReadBy, u.ID)
		}
	}
}
