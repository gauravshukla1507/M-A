// Package trackers creates work items in the acquirer's work trackers (Jira
// Cloud and ServiceNow) through their REST APIs. It is called only by a person
// pressing "Push", never by an agent, and it only creates items: it never
// reads, updates or deletes anything in the tracker.
package trackers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Config is one tracker connection, read from the environment.
type Config struct {
	System    string // jira | servicenow
	BaseURL   string
	User      string
	Secret    string
	Project   string // Jira project key
	IssueType string // Jira issue type
	Table     string // ServiceNow table
}

// FromEnv returns the trackers whose settings are complete.
//
//	JIRA_BASE_URL, JIRA_EMAIL, JIRA_API_TOKEN, JIRA_PROJECT_KEY [, JIRA_ISSUE_TYPE=Task]
//	SERVICENOW_INSTANCE_URL, SERVICENOW_USER, SERVICENOW_PASSWORD [, SERVICENOW_TABLE=task]
func FromEnv() map[string]Config {
	out := map[string]Config{}
	j := Config{System: "jira", BaseURL: trim(os.Getenv("JIRA_BASE_URL")), User: os.Getenv("JIRA_EMAIL"), Secret: os.Getenv("JIRA_API_TOKEN"),
		Project: os.Getenv("JIRA_PROJECT_KEY"), IssueType: envOr("JIRA_ISSUE_TYPE", "Task")}
	if j.BaseURL != "" && j.User != "" && j.Secret != "" && j.Project != "" {
		out["jira"] = j
	}
	s := Config{System: "servicenow", BaseURL: trim(os.Getenv("SERVICENOW_INSTANCE_URL")), User: os.Getenv("SERVICENOW_USER"), Secret: os.Getenv("SERVICENOW_PASSWORD"),
		Table: envOr("SERVICENOW_TABLE", "task")}
	if s.BaseURL != "" && s.User != "" && s.Secret != "" {
		out["servicenow"] = s
	}
	return out
}

// Target describes where items will land, without any secret.
func (c Config) Target() string {
	u, err := url.Parse(c.BaseURL)
	host := c.BaseURL
	if err == nil && u.Host != "" {
		host = u.Host
	}
	if c.System == "jira" {
		return fmt.Sprintf("%s · project %s · %s", host, c.Project, c.IssueType)
	}
	return fmt.Sprintf("%s · table %s", host, c.Table)
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func trim(s string) string { return strings.TrimRight(strings.TrimSpace(s), "/") }

// Item is one work item to create.
type Item struct {
	Ref         string // Accreta's ID, written into the item so people can trace it back
	Summary     string
	Description string
	Labels      []string
}

// Result identifies the created item in the tracker.
type Result struct {
	Key string
	URL string
}

var client = &http.Client{Timeout: 20 * time.Second}

// Create makes one item. Errors carry the tracker's own message, never credentials.
func (c Config) Create(ctx context.Context, it Item) (Result, error) {
	switch c.System {
	case "jira":
		return c.jira(ctx, it)
	case "servicenow":
		return c.serviceNow(ctx, it)
	}
	return Result{}, fmt.Errorf("unknown tracker %q", c.System)
}

var labelSafe = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

func (c Config) jira(ctx context.Context, it Item) (Result, error) {
	labels := []string{}
	for _, l := range it.Labels {
		if l = labelSafe.ReplaceAllString(l, "-"); l != "" {
			labels = append(labels, l)
		}
	}
	// Jira Cloud REST v3 takes the description in Atlassian Document Format.
	var paras []map[string]any
	for _, line := range strings.Split(it.Description+"\n\nAccreta reference: "+it.Ref, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		paras = append(paras, map[string]any{"type": "paragraph", "content": []map[string]any{{"type": "text", "text": line}}})
	}
	body := map[string]any{"fields": map[string]any{
		"project":     map[string]string{"key": c.Project},
		"issuetype":   map[string]string{"name": c.IssueType},
		"summary":     clip(it.Summary, 250),
		"labels":      labels,
		"description": map[string]any{"type": "doc", "version": 1, "content": paras},
	}}
	var out struct {
		Key           string            `json:"key"`
		ErrorMessages []string          `json:"errorMessages"`
		Errors        map[string]string `json:"errors"`
	}
	status, err := c.post(ctx, c.BaseURL+"/rest/api/3/issue", body, &out)
	if err != nil {
		return Result{}, err
	}
	if status >= 300 || out.Key == "" {
		msgs := append([]string{}, out.ErrorMessages...)
		for k, v := range out.Errors {
			msgs = append(msgs, k+": "+v)
		}
		return Result{}, fmt.Errorf("jira HTTP %d: %s", status, strings.Join(msgs, "; "))
	}
	return Result{Key: out.Key, URL: c.BaseURL + "/browse/" + out.Key}, nil
}

func (c Config) serviceNow(ctx context.Context, it Item) (Result, error) {
	body := map[string]string{
		"short_description":   clip(it.Summary, 160),
		"description":         it.Description + "\n\nAccreta reference: " + it.Ref + "\nLabels: " + strings.Join(it.Labels, ", "),
		"correlation_id":      it.Ref,
		"correlation_display": "Accreta",
	}
	var out struct {
		Result struct {
			SysID  string `json:"sys_id"`
			Number string `json:"number"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
			Detail  string `json:"detail"`
		} `json:"error"`
	}
	status, err := c.post(ctx, c.BaseURL+"/api/now/table/"+url.PathEscape(c.Table), body, &out)
	if err != nil {
		return Result{}, err
	}
	if status >= 300 || out.Result.SysID == "" {
		msg := "no record returned"
		if out.Error != nil {
			msg = strings.TrimSpace(out.Error.Message + " " + out.Error.Detail)
		}
		return Result{}, fmt.Errorf("servicenow HTTP %d: %s", status, msg)
	}
	key := out.Result.Number
	if key == "" {
		key = out.Result.SysID
	}
	return Result{Key: key, URL: c.BaseURL + "/nav_to.do?uri=" + url.QueryEscape(c.Table+".do?sys_id="+out.Result.SysID)}, nil
}

func (c Config) post(ctx context.Context, endpoint string, body, out any) (int, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	req.SetBasicAuth(c.User, c.Secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%s unreachable: %v", c.System, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = json.Unmarshal(raw, out)
	return resp.StatusCode, nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
