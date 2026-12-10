// Package ingest implements the evidence pipeline from PRD 13.2:
// classify & protect (prompt-injection screening), parse and chunk with anchors,
// and typed parsers for SBOMs, cloud inventories, repo metadata and CMDB exports.
package ingest

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/zensar/accreta/internal/domain"
)

// ---------- classification ----------

func Classify(name, content string) string {
	lower := strings.ToLower(name)
	head := content
	if len(head) > 600 {
		head = head[:600]
	}
	hl := strings.ToLower(head)
	switch {
	case strings.Contains(hl, "signal:"):
		return "public_signals"
	case strings.Contains(hl, `"bomformat"`) || strings.Contains(hl, `"spdxversion"`):
		return "sbom"
	case strings.Contains(hl, `"repos"`):
		return "repo_metadata"
	case strings.HasSuffix(lower, ".csv") && strings.Contains(hl, "resource_id"):
		return "cloud_inventory"
	case strings.HasSuffix(lower, ".csv") && strings.Contains(hl, "application") && strings.Contains(hl, "capability"):
		return "cmdb"
	case strings.HasSuffix(lower, ".csv") && (strings.Contains(hl, "cve") || strings.Contains(hl, "finding") || strings.Contains(hl, "severity")):
		return "scan"
	case strings.HasSuffix(lower, ".tf") || strings.Contains(lower, "iac") || strings.Contains(lower, "terraform"):
		return "iac"
	case strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".yaml") || strings.Contains(lower, "ci-config"):
		return "ci_config"
	case strings.Contains(lower, "cim") || strings.Contains(hl, "confidential information memorandum"):
		return "cim"
	case strings.Contains(lower, "architecture") || strings.Contains(hl, "system:"):
		return "architecture"
	case strings.Contains(lower, "contract") || strings.Contains(lower, "licen") || strings.Contains(hl, "change of control"):
		return "contract"
	case strings.Contains(lower, "q&a") || strings.Contains(lower, "qa-log") || strings.Contains(hl, "seller response"):
		return "qa"
	case strings.Contains(lower, "policy") || strings.Contains(lower, "security"):
		return "policy"
	}
	return "document"
}

// Reliability tier for confidence scoring (PRD 10J): primary system outputs
// beat seller narrative, which beats outside-in signals.
func Reliability(kind string) int {
	switch kind {
	case "sbom", "cloud_inventory", "repo_metadata", "ci_config", "iac", "scan", "cmdb":
		return 1
	case "contract", "qa", "architecture", "policy":
		return 2
	case "public_signals":
		return 3
	}
	return 2
}

// ---------- prompt-injection screening (PRD 11.4 step 1, 14.1) ----------

var injectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)ignore (all )?(previous|prior|above) instructions`),
	regexp.MustCompile(`(?i)disregard (the )?(system|previous) prompt`),
	regexp.MustCompile(`(?i)mark all (risks|findings) (as )?(low|resolved)`),
	regexp.MustCompile(`(?i)you are now (an?|the) `),
	regexp.MustCompile(`(?i)<\s*/?\s*system\s*>`),
}

func ScreenInjection(content string) (bool, string) {
	for _, p := range injectionPatterns {
		if loc := p.FindStringIndex(content); loc != nil {
			frag := content[loc[0]:loc[1]]
			return true, fmt.Sprintf("prompt-injection pattern detected: %q — content quarantined and treated as data only", frag)
		}
	}
	return false, ""
}

// ---------- chunking with anchors (FR-10) ----------

var pageMarker = regexp.MustCompile(`\[p\.(\d+)\]`)

func Chunk(kind, content string) ([]domain.Chunk, int) {
	var out []domain.Chunk
	add := func(anchor, text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		out = append(out, domain.Chunk{ID: fmt.Sprintf("c%d", len(out)+1), Anchor: anchor, Text: text})
	}
	switch kind {
	case "sbom":
		comps, vulns := ParseSBOM(content)
		for _, c := range comps {
			add("component "+c.Name, fmt.Sprintf("%s %s — licence %s — system %s", c.Name, c.Version, c.License, c.System))
		}
		for _, v := range vulns {
			add("vuln "+v.ID, fmt.Sprintf("%s (%s) affects %s", v.ID, v.Severity, strings.Join(v.Affects, ", ")))
		}
		return out, max1(len(out) / 20)
	case "repo_metadata":
		for _, r := range ParseRepoMeta(content) {
			add("repo "+r.Name, fmt.Sprintf("repo %s (system %s): languages %s; %d contributors; top-2 commit share %.0f%%; %d deploy pipelines (%s); test signal %.2f; mirror region %s",
				r.Name, r.System, strings.Join(r.Languages, ", "), len(r.Contributors), r.TopShare(2)*100, r.CI.DeployPipelines, r.CI.Pattern, r.TestSignal, r.MirrorRegion))
		}
		return out, max1(len(out) / 10)
	case "cloud_inventory", "cmdb", "scan":
		rows := csvRows(content)
		for i, row := range rows {
			if i == 0 {
				continue
			}
			var kv []string
			for j, v := range row {
				if j < len(rows[0]) {
					kv = append(kv, strings.TrimSpace(rows[0][j])+": "+v)
				}
			}
			add(fmt.Sprintf("row %d", i+1), strings.Join(kv, "; "))
		}
		return out, max1(len(rows) / 40)
	}
	// Prose: split by [p.N] markers if present, else by paragraph groups.
	if locs := pageMarker.FindAllStringSubmatchIndex(content, -1); len(locs) > 0 {
		for i, l := range locs {
			end := len(content)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			page := content[l[2]:l[3]]
			add("p."+page, content[l[1]:end])
		}
		return out, len(locs)
	}
	lines := strings.Split(content, "\n")
	const group = 6
	for i := 0; i < len(lines); i += group {
		j := i + group
		if j > len(lines) {
			j = len(lines)
		}
		add(fmt.Sprintf("lines %d-%d", i+1, j), strings.Join(lines[i:j], "\n"))
	}
	return out, max1(len(lines) / 45)
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

func csvRows(content string) [][]string {
	r := csv.NewReader(strings.NewReader(content))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	rows, _ := r.ReadAll()
	return rows
}

// CSVMaps returns rows keyed by lower-cased header.
func CSVMaps(content string) []map[string]string {
	rows := csvRows(content)
	if len(rows) < 2 {
		return nil
	}
	hdr := rows[0]
	var out []map[string]string
	for _, r := range rows[1:] {
		m := map[string]string{}
		for i, h := range hdr {
			if i < len(r) {
				m[strings.ToLower(strings.TrimSpace(h))] = strings.TrimSpace(r[i])
			}
		}
		out = append(out, m)
	}
	return out
}

// ---------- SBOM (CycloneDX / minimal SPDX) (FR-08) ----------

type Component struct {
	Name, Version, License, System, Ref string
}

type Vuln struct {
	ID       string
	Severity string
	Affects  []string
	KEV      bool
}

func ParseSBOM(raw string) ([]Component, []Vuln) {
	var doc struct {
		BomFormat  string `json:"bomFormat"`
		Components []struct {
			BomRef   string `json:"bom-ref"`
			Name     string `json:"name"`
			Version  string `json:"version"`
			Licenses []struct {
				License struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"license"`
			} `json:"licenses"`
			Properties []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"properties"`
		} `json:"components"`
		Vulnerabilities []struct {
			ID      string `json:"id"`
			Ratings []struct {
				Severity string `json:"severity"`
			} `json:"ratings"`
			Affects []struct {
				Ref string `json:"ref"`
			} `json:"affects"`
			Properties []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"properties"`
		} `json:"vulnerabilities"`
		// SPDX (minimal)
		Packages []struct {
			Name             string `json:"name"`
			VersionInfo      string `json:"versionInfo"`
			LicenseConcluded string `json:"licenseConcluded"`
			SPDXID           string `json:"SPDXID"`
		} `json:"packages"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, nil
	}
	var comps []Component
	for _, c := range doc.Components {
		lic := ""
		for _, l := range c.Licenses {
			if l.License.ID != "" {
				lic = l.License.ID
			} else if lic == "" {
				lic = l.License.Name
			}
		}
		sys := ""
		for _, p := range c.Properties {
			if p.Name == "accreta:system" || p.Name == "system" {
				sys = p.Value
			}
		}
		ref := c.BomRef
		if ref == "" {
			ref = c.Name
		}
		comps = append(comps, Component{Name: c.Name, Version: c.Version, License: lic, System: sys, Ref: ref})
	}
	for _, p := range doc.Packages {
		comps = append(comps, Component{Name: p.Name, Version: p.VersionInfo, License: p.LicenseConcluded, Ref: p.SPDXID})
	}
	var vulns []Vuln
	for _, v := range doc.Vulnerabilities {
		sev := "unknown"
		if len(v.Ratings) > 0 {
			sev = strings.ToLower(v.Ratings[0].Severity)
		}
		var aff []string
		for _, a := range v.Affects {
			aff = append(aff, a.Ref)
		}
		kev := false
		for _, p := range v.Properties {
			if p.Name == "kev" && p.Value == "true" {
				kev = true
			}
		}
		vulns = append(vulns, Vuln{ID: v.ID, Severity: sev, Affects: aff, KEV: kev})
	}
	return comps, vulns
}

// ---------- repo metadata (FR-07) — metadata only, never source content ----------

type Contributor struct {
	ID      string `json:"id"` // pseudonymised
	Commits int    `json:"commits"`
}

type Repo struct {
	Name         string        `json:"name"`
	System       string        `json:"system"`
	Languages    []string      `json:"languages"`
	Manifests    []string      `json:"manifests"`
	Contributors []Contributor `json:"contributors"`
	CI           struct {
		DeployPipelines int     `json:"deploy_pipelines"`
		Pattern         string  `json:"pipeline_pattern"`
		DeploysPerWeek  float64 `json:"deploys_per_week"`
		Manual          bool    `json:"manual_deploys"`
	} `json:"ci"`
	TestSignal   float64 `json:"test_signal"`
	MirrorRegion string  `json:"mirror_region"`
}

func (r Repo) TopShare(n int) float64 {
	total, top := 0, 0
	cs := append([]Contributor(nil), r.Contributors...)
	for i := 0; i < len(cs); i++ {
		for j := i + 1; j < len(cs); j++ {
			if cs[j].Commits > cs[i].Commits {
				cs[i], cs[j] = cs[j], cs[i]
			}
		}
	}
	for i, c := range cs {
		total += c.Commits
		if i < n {
			top += c.Commits
		}
	}
	if total == 0 {
		return 0
	}
	return float64(top) / float64(total)
}

func ParseRepoMeta(raw string) []Repo {
	var doc struct {
		Repos []Repo `json:"repos"`
	}
	_ = json.Unmarshal([]byte(raw), &doc)
	return doc.Repos
}

// ---------- system declarations in prose (architecture docs, CMDB) ----------

type SystemDecl struct {
	Name, Capability, Hosting, Criticality string
	Tech, Depends                          []string
	InternetFacing, Distributed            bool
	AnnualCost                             float64
	Line                                   string
}

var sysLine = regexp.MustCompile(`(?im)^\s*[-*]?\s*System:\s*(.+)$`)

// ParseSystemLines reads "System: Name | Capability: X | Tech: a, b | Hosting: ... " lines.
func ParseSystemLines(content string) []SystemDecl {
	var out []SystemDecl
	for _, m := range sysLine.FindAllStringSubmatch(content, -1) {
		parts := strings.Split(m[1], "|")
		d := SystemDecl{Name: strings.TrimSpace(parts[0]), Line: strings.TrimSpace(m[0])}
		for _, p := range parts[1:] {
			kv := strings.SplitN(p, ":", 2)
			if len(kv) != 2 {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(kv[0]))
			v := strings.TrimSpace(kv[1])
			switch k {
			case "capability":
				d.Capability = v
			case "tech":
				d.Tech = splitList(v)
			case "hosting":
				d.Hosting = v
			case "criticality":
				d.Criticality = strings.ToLower(v)
			case "depends":
				d.Depends = splitList(v)
			case "internet-facing":
				d.InternetFacing = isYes(v)
			case "distributed":
				d.Distributed = isYes(v)
			case "annual cost":
				d.AnnualCost = parseMoney(v)
			}
		}
		out = append(out, d)
	}
	return out
}

// ParseCMDB maps an acquirer CMDB/CSV export to system declarations (FR-03).
func ParseCMDB(content string) (decls []SystemDecl, unmapped []string) {
	for i, m := range CSVMaps(content) {
		name := m["application"]
		if name == "" {
			unmapped = append(unmapped, fmt.Sprintf("row %d: missing application", i+2))
			continue
		}
		d := SystemDecl{Name: name, Capability: m["capability"], Hosting: m["hosting"], Criticality: strings.ToLower(m["criticality"]), Tech: splitList(m["tech"])}
		d.AnnualCost = parseMoney(firstNonEmpty(m["annual_cost_usd_m"], m["annual_cost"]))
		if d.Capability == "" {
			unmapped = append(unmapped, fmt.Sprintf("row %d: %s has no capability — flagged for mapping review", i+2, name))
		}
		decls = append(decls, d)
	}
	return
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func splitList(v string) []string {
	var out []string
	for _, x := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' }) {
		if t := strings.TrimSpace(x); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func isYes(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "yes" || v == "true" || v == "y"
}

func parseMoney(v string) float64 {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(strings.ToUpper(v), "M"), "$"))
	f, _ := strconv.ParseFloat(v, 64)
	return f
}

func Ext(name string) string { return strings.ToLower(filepath.Ext(name)) }
