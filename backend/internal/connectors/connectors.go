// Package connectors pulls evidence from external sources into a deal (PRD 13.5):
// read-only GitHub repository metadata (FR-07) and a VDR export folder sync (FR-05).
package connectors

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/ingest"
	"github.com/zensar/accreta/internal/store"
)

type Manager struct {
	E          *agents.Engine
	GitHubAPI  string // default https://api.github.com
	VDRRoot    string // VDR export drop folder; one sub-folder per deal ID
	HTTP       *http.Client
	PollPeriod time.Duration
}

func New(e *agents.Engine) *Manager {
	api := os.Getenv("GITHUB_API_URL")
	if api == "" {
		api = "https://api.github.com"
	}
	period := 60 * time.Second
	if v, err := time.ParseDuration(os.Getenv("VDR_SYNC_INTERVAL")); err == nil && v > 0 {
		period = v
	}
	return &Manager{E: e, GitHubAPI: strings.TrimRight(api, "/"), VDRRoot: os.Getenv("VDR_SYNC_ROOT"), HTTP: &http.Client{Timeout: 20 * time.Second}, PollPeriod: period}
}

func (m *Manager) record(dealID string, c domain.Connector) {
	m.E.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			return
		}
		for i, x := range d.Connectors {
			if x.Kind == c.Kind && x.Target == c.Target {
				d.Connectors[i] = &c
				return
			}
		}
		d.Connectors = append(d.Connectors, &c)
	})
}

// ============ GitHub (read-only metadata, no source content) ============

type GitHubRequest struct {
	Repos     []string          `json:"repos"` // owner/name
	Token     string            `json:"token"`
	SystemMap map[string]string `json:"systemMap"` // repo -> system name
}

var ErrWriteScope = errors.New("token has write scopes — use a fine-grained, read-only token (contents: read, metadata: read)")

func (m *Manager) get(url, token string, out any) (http.Header, error) {
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := m.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 300 {
		var e struct{ Message string }
		_ = json.Unmarshal(b, &e)
		return resp.Header, fmt.Errorf("GitHub %d: %s", resp.StatusCode, firstNonEmpty(e.Message, http.StatusText(resp.StatusCode)))
	}
	if out != nil {
		_ = json.Unmarshal(b, out)
	}
	return resp.Header, nil
}

// verifyReadOnly checks classic-token scopes before any repository call (FR-07).
func (m *Manager) verifyReadOnly(token string) error {
	if token == "" {
		return nil
	}
	h, err := m.get(m.GitHubAPI+"/", token, nil)
	if err != nil {
		return err
	}
	for _, s := range strings.Split(h.Get("X-OAuth-Scopes"), ",") {
		switch strings.TrimSpace(s) {
		case "repo", "public_repo", "write:packages", "admin:org", "admin:repo_hook", "delete_repo", "workflow":
			return ErrWriteScope
		}
	}
	return nil
}

func (m *Manager) ImportGitHub(dealID, userID string, req GitHubRequest) (string, error) {
	if len(req.Repos) == 0 {
		return "", errors.New("list at least one repository as owner/name")
	}
	if err := m.verifyReadOnly(req.Token); err != nil {
		m.record(dealID, domain.Connector{Kind: "github", Target: strings.Join(req.Repos, ", "), Status: "blocked", Detail: err.Error()})
		return "", err
	}
	type contributor struct {
		ID      string `json:"id"`
		Commits int    `json:"commits"`
	}
	type repoOut struct {
		Name         string        `json:"name"`
		System       string        `json:"system"`
		Languages    []string      `json:"languages"`
		Manifests    []string      `json:"manifests"`
		Contributors []contributor `json:"contributors"`
		CI           struct {
			DeployPipelines int     `json:"deploy_pipelines"`
			Pattern         string  `json:"pipeline_pattern"`
			DeploysPerWeek  float64 `json:"deploys_per_week"`
			Manual          bool    `json:"manual_deploys"`
		} `json:"ci"`
		TestSignal   float64 `json:"test_signal"`
		MirrorRegion string  `json:"mirror_region"`
	}
	var repos []repoOut
	var errs []string
	for _, full := range req.Repos {
		full = strings.Trim(strings.TrimSpace(full), "/")
		var meta struct {
			Name string `json:"name"`
		}
		if _, err := m.get(m.GitHubAPI+"/repos/"+full, req.Token, &meta); err != nil {
			errs = append(errs, full+": "+err.Error())
			continue
		}
		r := repoOut{Name: full, System: firstNonEmpty(req.SystemMap[full], req.SystemMap[meta.Name], meta.Name)}
		var langs map[string]int
		_, _ = m.get(m.GitHubAPI+"/repos/"+full+"/languages", req.Token, &langs)
		for l := range langs {
			r.Languages = append(r.Languages, l)
		}
		var contribs []struct {
			Login         string `json:"login"`
			Contributions int    `json:"contributions"`
		}
		_, _ = m.get(m.GitHubAPI+"/repos/"+full+"/contributors?per_page=100", req.Token, &contribs)
		for _, c := range contribs {
			h := sha256.Sum256([]byte(dealID + c.Login)) // pseudonymised per deal (no identities stored)
			r.Contributors = append(r.Contributors, contributor{ID: "dev-" + hex.EncodeToString(h[:3]), Commits: c.Contributions})
		}
		var wf struct {
			Workflows []struct {
				Name string `json:"name"`
				Path string `json:"path"`
			} `json:"workflows"`
		}
		_, _ = m.get(m.GitHubAPI+"/repos/"+full+"/actions/workflows", req.Token, &wf)
		for _, w := range wf.Workflows {
			if strings.Contains(strings.ToLower(w.Name+w.Path), "deploy") {
				r.CI.DeployPipelines++
				r.CI.Pattern = filepath.Base(w.Path)
			}
		}
		repos = append(repos, r)
	}
	if len(repos) == 0 {
		m.record(dealID, domain.Connector{Kind: "github", Target: strings.Join(req.Repos, ", "), Status: "failed", Detail: strings.Join(errs, "; ")})
		return "", errors.New(strings.Join(errs, "; "))
	}
	b, _ := json.MarshalIndent(map[string]any{"repos": repos}, "", " ")
	now := time.Now().UTC()
	name := fmt.Sprintf("github-metadata-%s.json", now.Format("20060102-150405"))
	ev, err := m.E.AddEvidence(dealID, userID, name, string(b), "git", "target", "confidential")
	status := "ok"
	detail := fmt.Sprintf("%d repositories profiled (metadata only; contributors pseudonymised)", len(repos))
	if len(errs) > 0 {
		detail += "; skipped: " + strings.Join(errs, "; ")
	}
	if err != nil {
		status, detail = "failed", err.Error()
	}
	m.record(dealID, domain.Connector{Kind: "github", Target: strings.Join(req.Repos, ", "), Status: status, Detail: detail, LastRunAt: &now, Items: len(repos)})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s ingested as %s", ev.Name, ev.Kind), nil
}

// ============ VDR export folder sync (FR-05) ============

// SyncVDR ingests new files from VDR_SYNC_ROOT/<dealID>, preserving folder paths
// and de-duplicating by content hash.
func (m *Manager) SyncVDR(dealID string) (int, error) {
	if m.VDRRoot == "" {
		return 0, errors.New("VDR_SYNC_ROOT is not configured")
	}
	root := filepath.Join(m.VDRRoot, dealID)
	if _, err := os.Stat(root); err != nil {
		return 0, fmt.Errorf("no VDR export folder at %s", root)
	}
	known := map[string]bool{}
	m.E.S.Read(func(st *store.State) {
		if d := st.Deal(dealID); d != nil {
			for _, ev := range d.Evidence {
				known[ev.Hash] = true
			}
		}
	})
	added := 0
	err := filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err != nil || de.IsDir() || strings.HasPrefix(de.Name(), ".") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil || len(b) > 100<<20 {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		for _, f := range ingest.Extract(filepath.ToSlash(rel), b) {
			if f.Status == "failed" || known[store.Hash(f.Text)] {
				continue
			}
			if _, err := m.E.AddEvidence(dealID, "system", f.Name, f.Text, "vdr", "target", "confidential"); err == nil {
				added++
			}
		}
		return nil
	})
	now := time.Now().UTC()
	m.record(dealID, domain.Connector{Kind: "vdr_folder", Target: root, Status: "ok", Detail: fmt.Sprintf("%d new files ingested; folder paths preserved; duplicates skipped by hash", added), LastRunAt: &now, Items: added})
	return added, err
}

// Run polls the VDR folder for every open deal (new documents available ≤ 15 min).
func (m *Manager) Run() {
	if m.VDRRoot == "" {
		return
	}
	for range time.Tick(m.PollPeriod) {
		var ids []string
		m.E.S.Read(func(st *store.State) {
			for id, d := range st.Deals {
				if d.Deal.ClosedAt == nil {
					ids = append(ids, id)
				}
			}
		})
		for _, id := range ids {
			if _, err := os.Stat(filepath.Join(m.VDRRoot, id)); err == nil {
				_, _ = m.SyncVDR(id)
			}
		}
	}
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
