// Package llm is the model gateway (PRD 10F). The MVP ships with a deterministic
// heuristic mode so the platform runs with no external dependency. When
// ANTHROPIC_API_KEY is set, mandate parsing and Deal Q&A composition are routed
// to a hosted model; any failure falls back to heuristics (degraded mode never
// silently changes behaviour — the response records which mode produced it).
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type Client interface {
	Complete(ctx context.Context, system, prompt string) (Reply, error)
	Name() string
	Model() string
}

// Reply is a model response with the token counts the provider reported.
type Reply struct {
	Text         string
	Model        string
	InputTokens  int
	OutputTokens int
}

// Price is US dollars per million tokens.
type Price struct{ In, Out float64 }

// prices are the provider's list prices per million tokens (Claude API, first
// party, standard speed). Override with ACCRETA_MODEL_PRICE_IN / _OUT when the
// contract rate differs or the model is not listed.
var prices = map[string]Price{
	"claude-fable-5-2":  {8, 40},
	"claude-fable-5-1":  {10, 50},
	"claude-fable-5":    {10, 50},
	"claude-opus-5-5":   {4, 20},
	"claude-opus-5":     {5, 25},
	"claude-opus-4-8":   {5, 25},
	"claude-opus-4-7":   {5, 25},
	"claude-opus-4-6":   {5, 25},
	"claude-sonnet-5-5": {2, 10},
	"claude-sonnet-5":   {2, 10},
	"claude-sonnet-4-6": {3, 15},
	"claude-haiku-5-5":  {0.10, 0.50},
	"claude-haiku-4-5":  {1, 5},
}

// PriceFor returns the price for a model and whether one is known. The
// environment overrides win over the built-in table.
func PriceFor(model string) (Price, bool) {
	in, errIn := strconv.ParseFloat(os.Getenv("ACCRETA_MODEL_PRICE_IN"), 64)
	out, errOut := strconv.ParseFloat(os.Getenv("ACCRETA_MODEL_PRICE_OUT"), 64)
	if errIn == nil && errOut == nil && in >= 0 && out >= 0 {
		return Price{in, out}, true
	}
	p, ok := prices[model]
	return p, ok
}

// Cost prices a reply; ok is false when the model has no known price.
func Cost(r Reply) (usd float64, ok bool) {
	p, ok := PriceFor(r.Model)
	if !ok {
		return 0, false
	}
	return (float64(r.InputTokens)*p.In + float64(r.OutputTokens)*p.Out) / 1e6, true
}

// New returns a hosted client when configured, otherwise nil (heuristic mode).
func New() Client {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		return nil
	}
	model := os.Getenv("ACCRETA_MODEL")
	if model == "" {
		model = "claude-sonnet-5-5"
	}
	return &anthropic{key: key, model: model, http: &http.Client{Timeout: 180 * time.Second}}
}

type anthropic struct {
	key, model string
	http       *http.Client
}

func (a *anthropic) Name() string  { return "anthropic:" + a.model }
func (a *anthropic) Model() string { return a.model }

func (a *anthropic) Complete(ctx context.Context, system, prompt string) (Reply, error) {
	body, _ := json.Marshal(map[string]any{
		"model":      a.model,
		"max_tokens": 4096,
		"system":     system,
		"messages":   []map[string]string{{"role": "user", "content": prompt}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	req.Header.Set("x-api-key", a.key)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return Reply{}, err
	}
	defer resp.Body.Close()
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Model string `json:"model"`
		Usage struct {
			InputTokens              int `json:"input_tokens"`
			OutputTokens             int `json:"output_tokens"`
			CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
			CacheReadInputTokens     int `json:"cache_read_input_tokens"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Reply{}, err
	}
	if resp.StatusCode >= 300 {
		if out.Error != nil {
			return Reply{}, fmt.Errorf("model gateway: %s", out.Error.Message)
		}
		return Reply{}, fmt.Errorf("model gateway: HTTP %d", resp.StatusCode)
	}
	model := out.Model
	if model == "" {
		model = a.model
	}
	// Accreta sends no cache_control, so cache tokens are normally zero; if
	// any appear they are charged at the input rate, which over- rather than
	// under-states spend.
	rep := Reply{Model: model, InputTokens: out.Usage.InputTokens + out.Usage.CacheCreationInputTokens + out.Usage.CacheReadInputTokens, OutputTokens: out.Usage.OutputTokens}
	var sb strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			sb.WriteString(c.Text)
		}
	}
	rep.Text = sb.String()
	if sb.Len() == 0 {
		return rep, errors.New("model gateway: empty response")
	}
	return rep, nil
}

// ExtractJSON pulls the first JSON object out of a model response.
func ExtractJSON(s string) string {
	i := strings.Index(s, "{")
	j := strings.LastIndex(s, "}")
	if i < 0 || j <= i {
		return ""
	}
	return s[i : j+1]
}
