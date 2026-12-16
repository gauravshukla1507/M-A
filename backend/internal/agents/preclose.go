package agents

// Signing to closing: regulatory clearances and the gun-jumping guard (FR-35),
// seller AI-use terms (FR-36), W&I / RWI readiness (FR-37) and the Day-1
// go/no-go (FR-38). Thresholds are those in force in December 2026; the screen
// is a first pass for counsel, never a filing decision.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

var rolesRegulatory = []domain.Role{domain.RoleDealLead, domain.RoleDiligenceLead, domain.RoleExecutive}

// Conversion rates used to express local-currency thresholds in $M. They are
// stated in every screen result so nobody mistakes them for live rates.
const (
	usdPerEUR = 1.08
	usdPerGBP = 1.27
	usdPerCNY = 0.14
	inrPerUSD = 85.0
)

const fxNote = "Thresholds converted at €1 = $1.08, £1 = $1.27, ¥1 = $0.14, $1 = ₹85; confirm against the authority's own currency and turnover rules."

type screenRule struct {
	Regime, Jurisdiction, Authority, Kind string
	Mandatory, Suspensory, WorkingDays    bool
	ReviewDays                            int
}

var regimes = map[string]screenRule{
	"us_hsr":     {"us_hsr", "United States", "FTC / DOJ (HSR Act)", "merger_control", true, true, false, 30},
	"eu_eumr":    {"eu_eumr", "European Union", "European Commission (EUMR)", "merger_control", true, true, true, 25},
	"eu_eumr_13": {"eu_eumr_13", "European Union", "European Commission (EUMR Art. 1(3))", "merger_control", false, true, true, 25},
	"uk_cma":     {"uk_cma", "United Kingdom", "CMA (voluntary, non-suspensory)", "merger_control", false, false, true, 40},
	"in_cci":     {"in_cci", "India", "Competition Commission of India", "merger_control", true, true, false, 30},
	"cn_samr":    {"cn_samr", "China", "SAMR", "merger_control", true, true, false, 30},
	"us_cfius":   {"us_cfius", "United States", "CFIUS (mandatory declaration)", "fdi", true, true, false, 30},
	"us_cfius_v": {"us_cfius_v", "United States", "CFIUS (voluntary notice)", "fdi", false, false, false, 45},
	"uk_nsi":     {"uk_nsi", "United Kingdom", "UK NSI Act (ISU, Cabinet Office)", "fdi", true, true, true, 30},
	"in_pn3":     {"in_pn3", "India", "Government of India (Press Note 3 / Press Note 2 of 2026)", "fdi", true, true, false, 0},
	"uk_fca":     {"uk_fca", "United Kingdom", "FCA / PRA change in control", "sector", true, true, true, 60},
}

func hsrFee(v float64) string {
	switch {
	case v >= 5869:
		return "$2.46M"
	case v >= 2347:
		return "$875,000"
	case v >= 1174:
		return "$440,000"
	case v >= 586.9:
		return "$275,000"
	case v >= 189.6:
		return "$110,000"
	}
	return "$35,000"
}

// ScreenFilings returns the regimes the facts trigger, each with its reason.
func ScreenFilings(f domain.ClosingFacts) map[string]string {
	out := map[string]string{}
	if f.USNexus && f.DealValue > 133.9 {
		out["us_hsr"] = fmt.Sprintf("Transaction value $%.1fM exceeds the 2026 size-of-transaction threshold of $133.9M with a US nexus; 30-day waiting period; filing fee %s. Size-of-person tests and exemptions not checked.", f.DealValue, hsrFee(f.DealValue))
	}
	ww := f.AcquirerWorldwide + f.TargetWorldwide
	switch {
	case ww > 5000*usdPerEUR && f.AcquirerEU > 250*usdPerEUR && f.TargetEU > 250*usdPerEUR:
		out["eu_eumr"] = "Combined worldwide turnover above €5bn and each party above €250m in the EU (Art. 1(2)); Phase 1 is 25 working days after notification, and pre-notification usually takes months. The two-thirds rule is not checked."
	case ww > 2500*usdPerEUR && f.AcquirerEU > 100*usdPerEUR && f.TargetEU > 100*usdPerEUR:
		out["eu_eumr_13"] = "Combined worldwide turnover above €2.5bn and each party above €100m in the EU: Art. 1(3) may apply. Check the three-member-state tests and the two-thirds rule."
	}
	if f.TargetUK > 100*usdPerGBP || f.UKShareOfSupply25 {
		why := "25% share of supply in the UK"
		if f.TargetUK > 100*usdPerGBP {
			why = fmt.Sprintf("target UK turnover $%.0fM above £100m", f.TargetUK)
		}
		out["uk_cma"] = "CMA jurisdiction likely (" + why + "). Voluntary and non-suspensory, but the CMA can call the deal in and order a hold-separate; Phase 1 is 40 working days."
	}
	if f.IndiaSubstantialOps && f.DealValue*inrPerUSD > 20000 {
		out["in_cci"] = fmt.Sprintf("Deal value $%.0fM exceeds ₹2,000 crore and the target has substantial business operations in India; 30-day prima facie review, 150-day outer limit. Asset and turnover tests not checked.", f.DealValue)
	}
	cnEach := 800 * usdPerCNY
	if (ww > 12000*usdPerCNY || f.AcquirerChina+f.TargetChina > 4000*usdPerCNY) && f.AcquirerChina > cnEach && f.TargetChina > cnEach {
		out["cn_samr"] = "Turnover above the January 2024 SAMR thresholds (RMB 12bn worldwide or RMB 4bn China combined, and RMB 800m in China for each of two parties). Allow 4–8 weeks of pre-acceptance; review periods are background knowledge, confirm with counsel."
	}
	if f.AcquirerForeignToUS && f.USNexus {
		if f.TargetUSCriticalTech {
			out["us_cfius"] = "Foreign acquirer and a US business with critical technologies: a mandatory CFIUS declaration is due at least 30 days before closing. In 2025 CFIUS asked for a full notice in 25% of declarations, so budget for one."
		} else {
			out["us_cfius_v"] = "Foreign acquirer of a US business: a voluntary CFIUS notice is worth considering (45-day review, 45-day investigation). Not suspensory, but CFIUS can review a closed deal."
		}
	}
	if f.TargetUKNSISector {
		out["uk_nsi"] = "Target is active in the UK in a mandatory NSI Act sector: completing without approval makes the deal void. 30 working days to review after acceptance (median decision 29 working days in 2025-26)."
	}
	if f.AcquirerLandBorderOwner && f.TargetIndian {
		out["in_pn3"] = "Beneficial owner in a country sharing a land border with India: government approval needed under Press Note 3, unless a non-controlling stake of 10% or less qualifies for the automatic route (Press Note 2 of 2026). No fixed review period."
	}
	if f.TargetRegulatedFinUK {
		out["uk_fca"] = "FCA/PRA-authorised target: change-in-control approval is required before completion; 60 working days from a complete notice, plus up to 30 days of interruption."
	}
	return out
}

func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// addDays adds calendar or working days (weekends skipped; public holidays are not).
func addDays(from time.Time, n int, working bool) time.Time {
	if !working {
		return from.AddDate(0, 0, n)
	}
	t := from
	for n > 0 {
		t = t.AddDate(0, 0, 1)
		if t.Weekday() != time.Saturday && t.Weekday() != time.Sunday {
			n--
		}
	}
	return t
}

func filingPending(f *domain.Filing) bool { return !contains(domain.FilingDone, f.Status) }

// PreCloseBlock says why integration may not be implemented yet. Before every
// suspensory clearance is in, parties may plan integration but not carry it
// out (gun-jumping); a blocked deal cannot close at all.
func PreCloseBlock(d *store.DealData) error {
	var pending []string
	for _, f := range d.Filings {
		if f.Status == "blocked" {
			return fmt.Errorf("%w: %s blocked the deal; it cannot close", ErrConflict, f.Authority)
		}
		if f.Suspensory && filingPending(f) {
			pending = append(pending, f.Authority)
		}
	}
	if len(pending) > 0 {
		return fmt.Errorf("%w: gun-jumping guard — clearance still pending from %s. Integration can be planned but not carried out before clearance", ErrConflict, strings.Join(pending, ", "))
	}
	return nil
}

// CloseBlock adds the contract conditions to PreCloseBlock: the deal can move
// to Integration only when clearances are in and conditions precedent are met.
func CloseBlock(d *store.DealData) error {
	if err := PreCloseBlock(d); err != nil {
		return err
	}
	var open []string
	for _, c := range d.Closing {
		if c.Kind == "condition_precedent" && c.Status == "open" {
			open = append(open, c.ID)
		}
	}
	if len(open) > 0 {
		return fmt.Errorf("%w: conditions precedent still open (%s): satisfy or waive them before closing", ErrConflict, strings.Join(open, ", "))
	}
	return nil
}

// SaveFacts stores the deal facts and re-runs the screen. Screened filings keep
// their status; one no longer triggered is removed only if nobody has worked it.
func (e *Engine) SaveFacts(dealID, userID string, f domain.ClosingFacts) error {
	for _, v := range []float64{f.DealValue, f.AcquirerWorldwide, f.TargetWorldwide, f.AcquirerEU, f.TargetEU, f.AcquirerChina, f.TargetChina, f.TargetUK} {
		if v < 0 {
			return fmt.Errorf("%w: amounts cannot be negative", ErrConflict)
		}
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesRegulatory...)
		if aerr != nil {
			err = aerr
			return
		}
		now := time.Now().UTC()
		f.UpdatedBy, f.UpdatedAt = u.Name, now
		d.Facts = &f
		hits := ScreenFilings(f)
		kept := d.Filings[:0]
		have := map[string]bool{}
		for _, x := range d.Filings {
			if x.Source == "screen" && hits[x.Regime] == "" && x.Status == "to_assess" {
				continue
			}
			if x.Source == "screen" && hits[x.Regime] != "" {
				x.Basis = hits[x.Regime]
			}
			have[x.Regime] = true
			kept = append(kept, x)
		}
		d.Filings = kept
		keys := make([]string, 0, len(hits))
		for k := range hits {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if have[k] {
				continue
			}
			r := regimes[k]
			d.Filings = append(d.Filings, &domain.Filing{ID: st.NextID("RF"), DealID: dealID, Regime: k, Jurisdiction: r.Jurisdiction, Authority: r.Authority,
				Kind: r.Kind, Mandatory: r.Mandatory, Suspensory: r.Suspensory, ReviewDays: r.ReviewDays, WorkingDays: r.WorkingDays,
				Basis: hits[k], Status: "to_assess", Source: "screen", UpdatedBy: "Filing screen", UpdatedAt: now})
		}
		e.S.AuditLocked(st, u.Name, "user", "regulatory.screened", dealID, "", fmt.Sprintf("%d regimes flagged", len(hits)))
	})
	return err
}

type FilingInput struct {
	Jurisdiction *string `json:"jurisdiction"`
	Authority    *string `json:"authority"`
	Kind         *string `json:"kind"`
	Suspensory   *bool   `json:"suspensory"`
	ReviewDays   *int    `json:"reviewDays"`
	WorkingDays  *bool   `json:"workingDays"`
	Status       *string `json:"status"`
	FiledAt      *string `json:"filedAt"`
	DecisionDue  *string `json:"decisionDue"`
	DecidedAt    *string `json:"decidedAt"`
	Conditions   *string `json:"conditions"`
	Owner        *string `json:"owner"`
	Note         *string `json:"note"`
}

// SaveFiling adds a manual filing (fid == "") or updates one.
func (e *Engine) SaveFiling(dealID, fid, userID string, in FilingInput) (*domain.Filing, error) {
	if in.Status != nil && !contains(domain.FilingStatuses, *in.Status) {
		return nil, fmt.Errorf("%w: status must be one of %s", ErrConflict, strings.Join(domain.FilingStatuses, ", "))
	}
	if in.Kind != nil && !contains([]string{"merger_control", "fdi", "sector"}, *in.Kind) {
		return nil, fmt.Errorf("%w: kind must be merger_control, fdi or sector", ErrConflict)
	}
	for _, p := range []*string{in.FiledAt, in.DecisionDue, in.DecidedAt} {
		if p != nil && *p != "" {
			if _, okd := parseDay(*p); !okd {
				return nil, fmt.Errorf("%w: dates must be YYYY-MM-DD", ErrConflict)
			}
		}
	}
	var out *domain.Filing
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesRegulatory...)
		if aerr != nil {
			err = aerr
			return
		}
		now := time.Now().UTC()
		var f *domain.Filing
		if fid == "" {
			if in.Authority == nil || strings.TrimSpace(*in.Authority) == "" || in.Jurisdiction == nil || strings.TrimSpace(*in.Jurisdiction) == "" {
				err = fmt.Errorf("%w: jurisdiction and authority are required", ErrConflict)
				return
			}
			f = &domain.Filing{ID: st.NextID("RF"), DealID: dealID, Regime: "manual", Kind: "merger_control", Mandatory: true, Suspensory: true, Status: "to_assess", Source: "manual", Basis: "Added by " + u.Name}
			d.Filings = append(d.Filings, f)
		} else {
			for _, x := range d.Filings {
				if x.ID == fid {
					f = x
				}
			}
			if f == nil {
				err = ErrNotFound
				return
			}
		}
		set := func(dst *string, p *string) {
			if p != nil {
				*dst = strings.TrimSpace(*p)
			}
		}
		set(&f.Jurisdiction, in.Jurisdiction)
		set(&f.Authority, in.Authority)
		set(&f.Kind, in.Kind)
		set(&f.Conditions, in.Conditions)
		set(&f.Owner, in.Owner)
		set(&f.Note, in.Note)
		set(&f.DecidedAt, in.DecidedAt)
		if in.Suspensory != nil {
			f.Suspensory = *in.Suspensory
		}
		if in.ReviewDays != nil && *in.ReviewDays >= 0 {
			f.ReviewDays = *in.ReviewDays
		}
		if in.WorkingDays != nil {
			f.WorkingDays = *in.WorkingDays
		}
		if in.FiledAt != nil {
			f.FiledAt = strings.TrimSpace(*in.FiledAt)
			if in.DecisionDue == nil {
				f.DecisionDue = ""
				if t, okd := parseDay(f.FiledAt); okd && f.ReviewDays > 0 {
					f.DecisionDue = addDays(t, f.ReviewDays, f.WorkingDays).Format("2006-01-02")
				}
			}
		}
		set(&f.DecisionDue, in.DecisionDue)
		if in.Status != nil {
			s := *in.Status
			if s == "cleared_conditions" && f.Conditions == "" {
				err = fmt.Errorf("%w: record the conditions attached to the clearance", ErrConflict)
				return
			}
			if (s == "filed" || s == "phase1" || s == "phase2") && f.FiledAt == "" {
				err = fmt.Errorf("%w: record the filing date first", ErrConflict)
				return
			}
			if (s == "cleared" || s == "cleared_conditions" || s == "blocked") && f.DecidedAt == "" {
				f.DecidedAt = now.Format("2006-01-02")
			}
			f.Status = s
		}
		f.UpdatedBy, f.UpdatedAt = u.Name, now
		out = f
		e.S.AuditLocked(st, u.Name, "user", "regulatory.filing_updated", dealID, f.ID, f.Authority+": "+f.Status)
		if f.Status == "blocked" {
			e.S.EmitLocked(st, dealID, "Human", "EscalationRaised", fmt.Sprintf("%s recorded that %s blocked the deal", u.Name, f.Authority), "", f.ID)
		}
	})
	return out, err
}

// SetLongStop records the SPA outside date.
func (e *Engine) SetLongStop(dealID, userID, date string) error {
	if date != "" {
		if _, okd := parseDay(date); !okd {
			return fmt.Errorf("%w: date must be YYYY-MM-DD", ErrConflict)
		}
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesRegulatory...)
		if aerr != nil {
			err = aerr
			return
		}
		d.Deal.LongStopDate = date
		e.S.AuditLocked(st, u.Name, "user", "deal.long_stop", dealID, "", date)
	})
	return err
}

// FilingView is a filing plus derived flags.
type FilingView struct {
	*domain.Filing
	Pending bool `json:"pending"`
	Overdue bool `json:"overdue"` // decision date passed with no decision recorded
}

// ClosingReadiness is the signing-to-closing picture for one deal.
type ClosingReadiness struct {
	Facts         *domain.ClosingFacts  `json:"facts"`
	FxNote        string                `json:"fxNote"`
	Filings       []FilingView          `json:"filings"`
	LongStop      string                `json:"longStop"`
	CriticalPath  string                `json:"criticalPath"` // latest expected decision among pending suspensory filings
	CriticalAuth  string                `json:"criticalAuthority"`
	Undated       []string              `json:"undated"`      // pending suspensory filings with no expected decision date
	LongStopRisk  bool                  `json:"longStopRisk"` // critical path falls after the long-stop date
	PendingSusp   int                   `json:"pendingSuspensory"`
	OpenCPs       []*domain.ClosingItem `json:"openConditions"`
	OpenCovenants int                   `json:"openCovenants"`
	ConsentsOpen  int                   `json:"consentsOpen"`
	GunJumping    string                `json:"gunJumping"` // empty when integration may be implemented
	CloseBlocked  string                `json:"closeBlocked"`
	SellerAI      *domain.SellerAITerms `json:"sellerAi"`
	ModelAllowed  bool                  `json:"modelAllowed"`
	ModelReason   string                `json:"modelReason"`
}

func (e *Engine) BuildClosingReadiness(d *store.DealData) ClosingReadiness {
	today := time.Now().UTC().Format("2006-01-02")
	r := ClosingReadiness{Facts: d.Facts, FxNote: fxNote, LongStop: d.Deal.LongStopDate, Filings: []FilingView{}, OpenCPs: []*domain.ClosingItem{}, Undated: []string{}, SellerAI: d.Deal.SellerAI}
	for _, f := range d.Filings {
		p := filingPending(f)
		r.Filings = append(r.Filings, FilingView{Filing: f, Pending: p, Overdue: p && f.DecisionDue != "" && f.DecisionDue < today && f.Status != "phase2"})
		if f.Suspensory && p {
			r.PendingSusp++
			if f.DecisionDue == "" {
				r.Undated = append(r.Undated, f.Authority)
			} else if f.DecisionDue > r.CriticalPath {
				r.CriticalPath, r.CriticalAuth = f.DecisionDue, f.Authority
			}
		}
	}
	r.LongStopRisk = r.LongStop != "" && r.CriticalPath != "" && r.CriticalPath > r.LongStop
	for _, c := range d.Closing {
		if c.Status != "open" {
			continue
		}
		if c.Kind == "condition_precedent" {
			r.OpenCPs = append(r.OpenCPs, c)
		}
		if c.Kind == "pre_closing_covenant" {
			r.OpenCovenants++
		}
	}
	for _, c := range d.Consents {
		if c.Status != "received" && c.Status != "not_required" {
			r.ConsentsOpen++
		}
	}
	if err := PreCloseBlock(d); err != nil {
		r.GunJumping = err.Error()
	}
	if err := CloseBlock(d); err != nil {
		r.CloseBlocked = err.Error()
	}
	r.ModelAllowed, r.ModelReason = e.ModelStatusForDeal(d.Deal)
	return r
}

// ---------- seller AI-use terms (FR-36) ----------

// sellerAIBlock says why the deal's own terms forbid model use ("" = allowed).
func sellerAIBlock(deal *domain.Deal) string {
	t := deal.SellerAI
	switch {
	case t == nil:
		if Production() {
			return "blocked: record what the seller's NDA says about AI tools (Closing → Seller AI terms)"
		}
		return ""
	case t.Restriction == "prohibited":
		return "blocked: the seller's NDA prohibits AI tools on its information (" + t.DocumentRef + ")"
	case t.Restriction == "consent_required" && !t.ConsentGranted:
		return "blocked: the seller's NDA needs written consent before AI tools are used, and none is recorded"
	}
	return ""
}

// ModelStatusForDeal combines the tenant's provider terms, the deal's region
// pin and the seller's AI-use terms.
func (e *Engine) ModelStatusForDeal(deal *domain.Deal) (bool, string) {
	if why := sellerAIBlock(deal); why != "" {
		return false, why
	}
	allowed, why := e.ModelStatus()
	if allowed && !modelAllowedForDeal(deal.Region) {
		return false, "blocked: the deal is pinned to region " + deal.Region + " and the model runs elsewhere"
	}
	if allowed && deal.SellerAI == nil && why == "" {
		why = "seller's AI-use terms not recorded (allowed outside production)"
	}
	return allowed, why
}

type SellerAIInput struct {
	Restriction    string `json:"restriction"`
	ConsentGranted bool   `json:"consentGranted"`
	DocumentRef    string `json:"documentRef"`
}

func (e *Engine) SetSellerAI(dealID, userID string, in SellerAIInput) error {
	if !contains([]string{"none", "consent_required", "prohibited"}, in.Restriction) {
		return fmt.Errorf("%w: restriction must be none, consent_required or prohibited", ErrConflict)
	}
	if strings.TrimSpace(in.DocumentRef) == "" {
		return fmt.Errorf("%w: cite the NDA clause or consent letter", ErrConflict)
	}
	if in.Restriction != "consent_required" {
		in.ConsentGranted = false
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, domain.RoleDealLead, domain.RoleDiligenceLead)
		if aerr != nil {
			err = aerr
			return
		}
		d.Deal.SellerAI = &domain.SellerAITerms{Restriction: in.Restriction, ConsentGranted: in.ConsentGranted, DocumentRef: strings.TrimSpace(in.DocumentRef), RecordedBy: u.Name, RecordedAt: time.Now().UTC()}
		e.S.AuditLocked(st, u.Name, "user", "deal.seller_ai_terms", dealID, "", fmt.Sprintf("%s (consent=%v, %s)", in.Restriction, in.ConsentGranted, in.DocumentRef))
	})
	return err
}

// ---------- W&I / RWI readiness (FR-37) ----------

// CoverageArea is one diligence area as an insurer's underwriter sees it.
// ClaimsNote cites where post-close losses land (Aon 2026 Global Claims Study,
// North American RWI policies placed since 2019).
type CoverageArea struct {
	Key, Name, ClaimsNote string
	Domains               []string
}

var coverageAreas = []CoverageArea{
	{"financial", "Financial statements / QoE", "38% of paid RWI loss — the largest category; revenue recognition leads", []string{"qoe"}},
	{"legal", "Material contracts & corporate", "21% of paid loss", []string{"legal"}},
	{"compliance", "Compliance with laws & regulatory", "15.1% of paid loss; the most frequent notification category", []string{"regulatory"}},
	{"ip_oss", "IP & open-source licences", "11% of paid loss, doubled; licence and royalty disputes are 32% of IP loss", []string{"oss"}},
	{"tax", "Tax", "Over 10% of notifications; the top notification driver in EMEA", []string{"tax"}},
	{"technology", "Technology, architecture & hosting", "Feeds capex, hosting COGS and capitalised development in the QoE", []string{"landscape", "architecture", "engineering", "hosting"}},
	{"cyber", "Cyber & data protection", "Insurers often exclude cyber unless diligence is shown", []string{"cyber"}},
	{"commercial", "Commercial", "Material customer relationships are where fraud indicators most often arise", []string{"commercial"}},
	{"hr", "People & HR", "Wage-and-hour claims are frequent but small", []string{"hr"}},
	{"esg", "ESG & environmental", "Environmental risks are a standard exclusion without diligence", []string{"esg"}},
}

func areaFor(domainKey string) string {
	for _, a := range coverageAreas {
		if contains(a.Domains, domainKey) {
			return a.Key
		}
	}
	return "technology"
}

type CoverageRow struct {
	Key        string               `json:"key"`
	Name       string               `json:"name"`
	ClaimsNote string               `json:"claimsNote"`
	Approved   int                  `json:"approved"`
	Open       int                  `json:"open"`
	Mark       *domain.CoverageMark `json:"mark,omitempty"`
	Status     string               `json:"status"` // diligenced | in_progress | out_of_scope | gap
	Advice     string               `json:"advice"`
}

type KnownMatter struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Severity    string `json:"severity"`
	Area        string `json:"area"`
	Disposition string `json:"disposition"` // lever (status) or ""
	Advice      string `json:"advice"`
	Warn        bool   `json:"warn"`
}

type WIReadiness struct {
	Areas      []CoverageRow `json:"areas"`
	Gaps       int           `json:"gaps"`
	Known      []KnownMatter `json:"known"`
	Restricted int           `json:"restricted"` // approved findings hidden from this user
	Note       string        `json:"note"`
}

func BuildWIReadiness(d *store.DealData, u *domain.User) WIReadiness {
	r := WIReadiness{Areas: []CoverageRow{}, Known: []KnownMatter{},
		Note: "W&I / RWI covers unknown breaches only. Every matter the deal team knew before signing is excluded from cover, and an area with no diligence usually becomes a policy exclusion."}
	approved, open := map[string]int{}, map[string]int{}
	for _, f := range d.Findings {
		a := areaFor(f.Domain)
		switch f.Status {
		case "approved":
			approved[a]++
		case "rejected":
		default:
			open[a]++
		}
		if f.Status != "approved" {
			continue
		}
		if !CanSee(u, f.Label) {
			r.Restricted++
			continue
		}
		k := KnownMatter{ID: f.ID, Title: f.Title, Severity: string(f.Severity), Area: a}
		disp := f.Disposition
		switch {
		case disp == nil || disp.Status == "rejected":
			k.Advice = "Known before signing, so excluded from W&I/RWI cover: decide price, escrow or indemnity, condition precedent or pre-closing covenant."
			k.Warn = f.Severity == domain.SevCritical || f.Severity == domain.SevHigh
		case disp.Status == "pending_approval":
			k.Disposition = disp.Lever + " (awaiting approval)"
			k.Advice = "Decision awaiting approval."
		default:
			k.Disposition = disp.Lever
			k.Advice = "Treated by the confirmed decision."
			if disp.Lever == domain.DispAccept && (f.Severity == domain.SevCritical || f.Severity == domain.SevHigh) {
				k.Advice = "Accepted, but a known matter is uninsured: the buyer carries this risk with no seller protection."
				k.Warn = true
			}
		}
		r.Known = append(r.Known, k)
	}
	for _, a := range coverageAreas {
		row := CoverageRow{Key: a.Key, Name: a.Name, ClaimsNote: a.ClaimsNote, Approved: approved[a.Key], Open: open[a.Key]}
		if d.Coverage != nil {
			row.Mark = d.Coverage[a.Key]
		}
		switch {
		case row.Mark != nil && row.Mark.Status == "out_of_scope":
			row.Status, row.Advice = "out_of_scope", "Out of scope by decision: expect the insurer to exclude it."
		case row.Approved > 0 || (row.Mark != nil && row.Mark.Status == "reviewed_no_issues"):
			row.Status, row.Advice = "diligenced", "Diligence on record for the underwriting call."
		case row.Open > 0:
			row.Status, row.Advice = "in_progress", "Findings not yet approved: finish review before the underwriting call."
		default:
			row.Status, row.Advice = "gap", "No diligence recorded: import the adviser report or mark the area reviewed, or expect an exclusion."
			r.Gaps++
		}
		r.Areas = append(r.Areas, row)
	}
	return r
}

type CoverageInput struct {
	Status    string `json:"status"` // reviewed_no_issues | out_of_scope | "" (clear)
	ReportRef string `json:"reportRef"`
	Note      string `json:"note"`
}

func (e *Engine) MarkCoverage(dealID, area, userID string, in CoverageInput) error {
	found := false
	for _, a := range coverageAreas {
		found = found || a.Key == area
	}
	if !found {
		return ErrNotFound
	}
	if in.Status != "" && !contains([]string{"reviewed_no_issues", "out_of_scope"}, in.Status) {
		return fmt.Errorf("%w: status must be reviewed_no_issues or out_of_scope", ErrConflict)
	}
	if in.Status == "reviewed_no_issues" && strings.TrimSpace(in.ReportRef) == "" {
		return fmt.Errorf("%w: cite the report or work paper that shows the review", ErrConflict)
	}
	if in.Status == "out_of_scope" && strings.TrimSpace(in.Note) == "" {
		return fmt.Errorf("%w: say why the area is out of scope", ErrConflict)
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesRegulatory...)
		if aerr != nil {
			err = aerr
			return
		}
		if d.Coverage == nil {
			d.Coverage = map[string]*domain.CoverageMark{}
		}
		if in.Status == "" {
			delete(d.Coverage, area)
		} else {
			d.Coverage[area] = &domain.CoverageMark{Area: area, Status: in.Status, ReportRef: strings.TrimSpace(in.ReportRef), Note: strings.TrimSpace(in.Note), By: u.Name, At: time.Now().UTC()}
		}
		e.S.AuditLocked(st, u.Name, "user", "coverage.marked", dealID, area, in.Status)
	})
	return err
}

// ---------- Day-1 readiness and go/no-go (FR-38) ----------

var day1Functions = []string{"legal", "treasury", "finance", "payroll_hr", "it", "comms", "customers", "suppliers", "facilities"}

// day1Baseline is the minimum viable Day 1 across functions: payroll runs,
// cash moves, customers are invoiced, people can log in, notices are filed.
var day1Baseline = []struct {
	Function, Text string
	Critical       bool
}{
	{"legal", "Closing deliverables executed; board, officer and signatory changes filed", true},
	{"legal", "Licences, permits and regulator notifications filed or transferred", true},
	{"legal", "Insurance bound: D&O run-off, property and cyber", true},
	{"treasury", "Bank mandates and payment authorisation matrix updated; funds flow executed", true},
	{"finance", "Day-1 close calendar, intercompany set-up and delegation-of-authority matrix live", false},
	{"payroll_hr", "Payroll runs unchanged on the first pay date and benefits continue", true},
	{"payroll_hr", "Retention letters issued; works-council or union consultation complete where required", false},
	{"it", "Employees can sign in and e-mail across both companies (identity federation, mail routing, shared address list)", true},
	{"it", "Security baseline on anything connected: MFA, EDR, privileged-access review, change freeze on critical systems", true},
	{"comms", "Day-1 announcement, manager toolkit and FAQs approved", true},
	{"customers", "Customers can be invoiced and pay as before; key-account calls scheduled", true},
	{"suppliers", "Supplier notices sent; purchase orders and payments continue", false},
	{"facilities", "Badging and physical access for both workforces", false},
}

// LoadDay1Baseline adds the cross-functional baseline without touching existing items.
func (e *Engine) LoadDay1Baseline(dealID, userID string) (int, error) {
	n := 0
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		in := ensureIntegration(d)
		have := map[string]bool{}
		for _, it := range in.Day1 {
			have[it.Text] = true
		}
		for _, b := range day1Baseline {
			if have[b.Text] {
				continue
			}
			in.Day1 = append(in.Day1, &domain.Day1Item{ID: st.NextID("D1"), Text: b.Text, Function: b.Function, Critical: b.Critical})
			n++
		}
		e.S.AuditLocked(st, u.Name, "user", "day1.baseline_loaded", dealID, "", fmt.Sprintf("%d items", n))
	})
	return n, err
}

type FunctionReadiness struct {
	Function     string   `json:"function"`
	Total        int      `json:"total"`
	Done         int      `json:"done"`
	CriticalOpen []string `json:"criticalOpen"`
	RAG          string   `json:"rag"` // green | amber | red
}

type Day1Readiness struct {
	Functions    []FunctionReadiness `json:"functions"`
	CriticalOpen int                 `json:"criticalOpen"`
	Ready        bool                `json:"ready"`
	GunJumping   string              `json:"gunJumping"`
	Checkpoints  []*domain.GoNoGo    `json:"checkpoints"`
}

func BuildDay1Readiness(d *store.DealData) Day1Readiness {
	r := Day1Readiness{Functions: []FunctionReadiness{}, Checkpoints: []*domain.GoNoGo{}}
	by := map[string]*FunctionReadiness{}
	for _, f := range day1Functions {
		by[f] = &FunctionReadiness{Function: f, CriticalOpen: []string{}}
	}
	if d.Integration != nil {
		for _, it := range d.Integration.Day1 {
			fn := it.Function
			if by[fn] == nil {
				fn = "it"
			}
			x := by[fn]
			x.Total++
			if it.Done {
				x.Done++
			} else if it.Critical {
				x.CriticalOpen = append(x.CriticalOpen, it.ID)
				r.CriticalOpen++
			}
		}
		if d.Integration.GoNoGo != nil {
			r.Checkpoints = d.Integration.GoNoGo
		}
	}
	for _, f := range day1Functions {
		x := by[f]
		switch {
		case len(x.CriticalOpen) > 0:
			x.RAG = "red"
		case x.Done < x.Total:
			x.RAG = "amber"
		default:
			x.RAG = "green"
		}
		r.Functions = append(r.Functions, *x)
	}
	if err := PreCloseBlock(d); err != nil {
		r.GunJumping = err.Error()
	}
	r.Ready = r.CriticalOpen == 0
	return r
}

// RequestGoNoGo opens a go/no-go gate for a checkpoint. Every critical Day-1
// item must be done; at T-1 every suspensory clearance must also be in.
func (e *Engine) RequestGoNoGo(dealID, userID, checkpoint string) error {
	if !contains([]string{"T-14", "T-7", "T-1"}, checkpoint) {
		return fmt.Errorf("%w: checkpoint must be T-14, T-7 or T-1", ErrConflict)
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		rd := BuildDay1Readiness(d)
		if rd.CriticalOpen > 0 {
			var ids []string
			for _, f := range rd.Functions {
				ids = append(ids, f.CriticalOpen...)
			}
			err = fmt.Errorf("%w: %d critical Day-1 items are open (%s)", ErrConflict, rd.CriticalOpen, strings.Join(ids, ", "))
			return
		}
		if checkpoint == "T-1" {
			if cerr := CloseBlock(d); cerr != nil {
				err = cerr
				return
			}
		}
		in := ensureIntegration(d)
		for _, g := range in.GoNoGo {
			if g.Checkpoint == checkpoint && g.Status == "pending" {
				err = fmt.Errorf("%w: %s go/no-go is already awaiting a decision", ErrConflict, checkpoint)
				return
			}
		}
		done, total := 0, 0
		for _, f := range rd.Functions {
			done, total = done+f.Done, total+f.Total
		}
		now := time.Now().UTC()
		g := &domain.GoNoGo{ID: st.NextID("GO"), Checkpoint: checkpoint, Status: "pending", RequestedBy: u.Name, RequestedAt: now,
			Summary: fmt.Sprintf("%d of %d Day-1 items done, all critical items done", done, total)}
		in.GoNoGo = append(in.GoNoGo, g)
		e.createGateLocked(st, d, "day1_go", g.ID, "Day-1 go/no-go at "+checkpoint, g.Summary+". "+rd.GunJumping,
			[]domain.Role{domain.RoleDealLead, domain.RoleExecutive}, 24, map[string]string{"requestedBy": u.Name, "requestedById": u.ID, "checkpoint": checkpoint})
		e.S.AuditLocked(st, u.Name, "user", "day1.go_requested", dealID, g.ID, checkpoint)
	})
	return err
}

func applyGoNoGoLocked(d *store.DealData, g *domain.Gate, u *domain.User, decision, comment string, now time.Time) {
	if d.Integration == nil {
		return
	}
	for _, x := range d.Integration.GoNoGo {
		if x.ID == g.RefID && x.Status == "pending" {
			x.Status = "no_go"
			if decision == "approved" {
				x.Status = "go"
			}
			x.DecidedBy, x.DecidedAt, x.Comment = u.Name, &now, comment
		}
	}
}
