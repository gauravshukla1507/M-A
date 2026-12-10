package agents

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// ============ Clean-team tiers ============

// Labels are the evidence sensitivity tiers. standard and confidential are
// open to every deal member; the others need a matching clearance.
var Labels = []string{"standard", "confidential", "hr_sensitive", "clean_team"}

// Restricted reports whether a label needs a clearance to read.
func Restricted(label string) bool {
	return label != "" && label != "standard" && label != "confidential"
}

// LabelText is how a restricted label is named to people without clearance.
func LabelText(label string) string {
	switch label {
	case "clean_team":
		return "clean-team only (competitively sensitive)"
	case "hr_sensitive":
		return "HR-sensitive"
	}
	return label
}

// inheritLabelsLocked gives a finding the restricted label of any evidence it
// cites, so a clean-team document cannot leak through a finding about it.
func InheritLabelsLocked(d *store.DealData) {
	for _, f := range d.Findings {
		if Restricted(f.Label) {
			continue
		}
		for _, l := range f.Evidence {
			if ev := d.EvidenceByID(l.EvidenceID); ev != nil && Restricted(ev.Label) {
				f.Label = ev.Label
				break
			}
		}
	}
}

// SetClearance replaces a user's clearances. Admin only, audited.
func (e *Engine) SetClearance(actorID, userID string, clearance []string) (*domain.User, error) {
	for _, c := range clearance {
		if !Restricted(c) || !contains(Labels, c) {
			return nil, fmt.Errorf("%w: clearance must be one of hr_sensitive, clean_team", ErrConflict)
		}
	}
	var out *domain.User
	var err error
	e.S.Write(func(st *store.State) {
		a, u := st.Users[actorID], st.Users[userID]
		if a == nil || a.Role != domain.RoleAdmin {
			err = fmt.Errorf("%w: only a tenant admin changes clearances", ErrForbidden)
			return
		}
		if u == nil {
			err = ErrNotFound
			return
		}
		before := strings.Join(u.Clearance, ",")
		u.Clearance = append([]string{}, clearance...)
		sort.Strings(u.Clearance)
		e.S.AuditLocked(st, a.Name, "user", "user.clearance", "", userID, fmt.Sprintf("%s: [%s] → [%s]", u.Name, before, strings.Join(u.Clearance, ",")))
		cp := *u
		out = &cp
	})
	return out, err
}

// ============ Insider list and wall-crossing ============

func activeInsider(d *store.DealData, userID string) *domain.InsiderEntry {
	for _, x := range d.Insiders {
		if x.UserID == userID && x.CeasedAt == nil {
			return x
		}
	}
	return nil
}

// bringOverWallLocked records that a person now holds inside information on the deal.
func bringOverWallLocked(st *store.State, d *store.DealData, u *domain.User, by, reason string) {
	if activeInsider(d, u.ID) != nil {
		return
	}
	company := ""
	if st.Tenant != nil {
		company = st.Tenant.Name
	}
	d.Insiders = append(d.Insiders, &domain.InsiderEntry{ID: st.NextID("INS"), DealID: d.Deal.ID, UserID: u.ID, Name: u.Name, Email: u.Email,
		Company: company, Function: u.Title, Reason: reason, AddedBy: by, ObtainedAt: time.Now().UTC()})
}

func ceaseLocked(d *store.DealData, userID string) {
	if x := activeInsider(d, userID); x != nil {
		now := time.Now().UTC()
		x.CeasedAt = &now
	}
}

// SyncInsidersLocked puts every current member on the insider list.
func SyncInsidersLocked(st *store.State, d *store.DealData, by string) {
	for _, m := range d.Deal.Members {
		if u := st.Users[m]; u != nil {
			bringOverWallLocked(st, d, u, by, "Deal team member ("+strings.ReplaceAll(string(u.Role), "_", " ")+")")
		}
	}
}

// NeedsInsiderAck reports whether a member must acknowledge insider status
// before opening the deal. Admins are exempt so they can administer it.
func (e *Engine) NeedsInsiderAck(dealID, userID string) bool {
	need := false
	e.S.Read(func(st *store.State) { need = e.NeedsInsiderAckLocked(st, st.Deal(dealID), userID) })
	return need
}

func (e *Engine) NeedsInsiderAckLocked(st *store.State, d *store.DealData, userID string) bool {
	u := st.Users[userID]
	if d == nil || u == nil || !d.Deal.RequireInsiderAck || u.Role == domain.RoleAdmin {
		return false
	}
	x := activeInsider(d, userID)
	return x == nil || x.AcknowledgedAt == nil
}

// AcknowledgeInsider records that a member accepted their duties as an insider.
func (e *Engine) AcknowledgeInsider(dealID, userID string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID)
		if aerr != nil {
			err = aerr
			return
		}
		x := activeInsider(d, userID)
		if x == nil {
			bringOverWallLocked(st, d, u, u.Name, "Deal team member")
			x = activeInsider(d, userID)
		}
		if x.AcknowledgedAt == nil {
			now := time.Now().UTC()
			x.AcknowledgedAt = &now
		}
		e.S.AuditLocked(st, u.Name, "user", "insider.acknowledged", dealID, x.ID, "accepted insider duties: no dealing, no disclosure outside the deal team")
	})
	return err
}

type InsiderInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Company  string `json:"company"`
	Function string `json:"function"`
	Reason   string `json:"reason"`
}

var rolesInsiderAdmin = []domain.Role{domain.RoleDealLead, domain.RoleAdmin}

// AddExternalInsider wall-crosses someone outside the platform, such as an adviser.
func (e *Engine) AddExternalInsider(dealID, userID string, in InsiderInput) (*domain.InsiderEntry, error) {
	in.Name, in.Company, in.Reason = strings.TrimSpace(in.Name), strings.TrimSpace(in.Company), strings.TrimSpace(in.Reason)
	if in.Name == "" || in.Company == "" || in.Reason == "" {
		return nil, fmt.Errorf("%w: name, company and the reason for wall-crossing are required", ErrConflict)
	}
	var out *domain.InsiderEntry
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesInsiderAdmin...)
		if aerr != nil {
			err = aerr
			return
		}
		out = &domain.InsiderEntry{ID: st.NextID("INS"), DealID: dealID, Name: in.Name, Email: strings.TrimSpace(in.Email), Company: in.Company,
			Function: strings.TrimSpace(in.Function), Reason: in.Reason, AddedBy: u.Name, ObtainedAt: time.Now().UTC()}
		d.Insiders = append(d.Insiders, out)
		e.S.AuditLocked(st, u.Name, "user", "insider.wall_crossed", dealID, out.ID, in.Name+" ("+in.Company+"): "+in.Reason)
	})
	return out, err
}

// CeaseInsider ends an external person's insider status. Platform users stop
// being insiders when they leave the deal team.
func (e *Engine) CeaseInsider(dealID, entryID, userID string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesInsiderAdmin...)
		if aerr != nil {
			err = aerr
			return
		}
		for _, x := range d.Insiders {
			if x.ID == entryID {
				if x.UserID != "" && contains(d.Deal.Members, x.UserID) {
					err = fmt.Errorf("%w: %s is still on the deal team — remove them from the team instead", ErrConflict, x.Name)
					return
				}
				if x.CeasedAt == nil {
					now := time.Now().UTC()
					x.CeasedAt = &now
					e.S.AuditLocked(st, u.Name, "user", "insider.ceased", dealID, x.ID, x.Name)
				}
				return
			}
		}
		err = ErrNotFound
	})
	return err
}

func (e *Engine) Insiders(dealID, userID string) ([]*domain.InsiderEntry, error) {
	var out []*domain.InsiderEntry
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if _, aerr := actorLocked(st, d, userID); aerr != nil {
			err = aerr
			return
		}
		SyncInsidersLocked(st, d, "system (deal team)")
		for _, x := range d.Insiders {
			cp := *x
			out = append(out, &cp)
		}
	})
	return out, err
}

// InsiderCSV writes the list in the column order of the EU MAR insider-list
// template (Implementing Regulation 2016/347, Annex I). Personal fields the
// platform does not hold (birth surname, national ID, home address, personal
// phone) are left blank for compliance to complete.
func (e *Engine) InsiderCSV(dealID, userID string) (string, []byte, error) {
	var name string
	var buf bytes.Buffer
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesInsiderAdmin...)
		if aerr != nil {
			err = aerr
			return
		}
		SyncInsidersLocked(st, d, "system (deal team)")
		w := csv.NewWriter(&buf)
		_ = w.Write([]string{"First name(s)", "Surname(s)", "Birth surname(s)", "Professional telephone", "Company name and address", "Function and reason for being insider",
			"Obtained (date and time, UTC)", "Ceased (date and time, UTC)", "Date of birth", "National identification number", "Personal telephone", "Personal full home address",
			"Email", "Acknowledged (UTC)", "Added by"})
		for _, x := range d.Insiders {
			first, last := splitName(x.Name)
			ceased, ack := "", ""
			if x.CeasedAt != nil {
				ceased = x.CeasedAt.Format("2006-01-02 15:04")
			}
			if x.AcknowledgedAt != nil {
				ack = x.AcknowledgedAt.Format("2006-01-02 15:04")
			}
			_ = w.Write(safeRow([]string{first, last, "", "", x.Company, strings.TrimSpace(x.Function + " — " + x.Reason), x.ObtainedAt.Format("2006-01-02 15:04"), ceased, "", "", "", "", x.Email, ack, x.AddedBy}))
		}
		w.Flush()
		name = strings.ToLower(d.Deal.Codename) + "-insider-list.csv"
		e.S.AuditLocked(st, u.Name, "user", "insider.exported", dealID, "", fmt.Sprintf("%d entries", len(d.Insiders)))
	})
	return name, buf.Bytes(), err
}

// safeRow stops a typed name such as "=HYPERLINK(...)" running as a formula
// when the list is opened in a spreadsheet.
func safeRow(r []string) []string {
	for i, c := range r {
		if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
			r[i] = "'" + c
		}
	}
	return r
}

func splitName(n string) (string, string) {
	n = strings.TrimSpace(n)
	i := strings.LastIndex(n, " ")
	if i < 0 {
		return n, ""
	}
	return n[:i], n[i+1:]
}

// ============ Region pinning ============

var reRegion = regexp.MustCompile(`^[a-z]{2,6}(-[a-z0-9]{1,12})?$`)

// ServerRegion is where this server stores deal data, as declared by the operator.
func ServerRegion() string { return strings.ToLower(strings.TrimSpace(os.Getenv("ACCRETA_REGION"))) }

// ModelRegion is where the hosted model processes requests, as declared by the operator.
func ModelRegion() string {
	return strings.ToLower(strings.TrimSpace(os.Getenv("ACCRETA_MODEL_REGION")))
}

// CheckRegion refuses to place a pinned deal's data on a server in another region.
func CheckRegion(region string) error {
	if region == "" {
		return nil
	}
	if !reRegion.MatchString(region) {
		return fmt.Errorf("%w: region must be a short lowercase code such as eu, us, uk or in", ErrConflict)
	}
	if sr := ServerRegion(); sr != "" && sr != region {
		return fmt.Errorf("%w: this server stores data in region %q; a deal pinned to %q must be hosted on a server in that region", ErrConflict, sr, region)
	}
	return nil
}

// modelAllowedForDeal: a pinned deal's data goes only to a model in the same region.
func modelAllowedForDeal(region string) bool {
	return region == "" || ModelRegion() == region
}

// ResidencyStatus describes the deal's region pinning for the UI.
func ResidencyStatus(d *domain.Deal) string {
	switch {
	case d.Region == "":
		return "not pinned"
	case ServerRegion() == "":
		return "pinned to " + d.Region + " — not enforced: the server's region (ACCRETA_REGION) is not declared"
	case ServerRegion() != d.Region:
		return "pinned to " + d.Region + " but this server is in " + ServerRegion() + " — new evidence is refused"
	}
	s := "pinned to " + d.Region + " — stored in region"
	if ModelRegion() == d.Region {
		s += "; model calls stay in region"
	} else {
		s += "; model calls are off for this deal (model region " + orNone(ModelRegion()) + ")"
	}
	return s
}

func orNone(s string) string {
	if s == "" {
		return "not declared"
	}
	return s
}
