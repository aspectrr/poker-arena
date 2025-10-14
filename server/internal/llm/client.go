package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"
)

// Client calls OpenRouter API to obtain reasoning-driven poker actions.
type Client struct {
	HTTPClient   *http.Client
	APIKey       string
	BaseURL      string
	DefaultModel string
}

// DefaultBaseURL is the canonical OpenRouter endpoint for chat completions.
const DefaultBaseURL = "https://openrouter.ai/api/v1/chat/completions"

// NewClient creates a client with sane defaults driven by environment variables.
func NewClient() (*Client, error) {
	apiKey := os.Getenv("OPENROUTER_API_KEY")
	if apiKey == "" {
		return nil, errors.New("OPENROUTER_API_KEY is not set")
	}
	model := os.Getenv("OPENROUTER_MODEL")
	if model == "" {
		model = "openrouter/llama-3.1-8b-instruct"
	}
	model = strings.TrimSpace(model)
	return &Client{
		HTTPClient:   &http.Client{Timeout: 20 * time.Second},
		APIKey:       apiKey,
		BaseURL:      DefaultBaseURL,
		DefaultModel: model,
	}, nil
}

// DecisionRequest drives the agent prompt.
type DecisionRequest struct {
	GameState  any    `json:"game_state"`
	PlayerID   uint   `json:"player_id"`
	PlayerName string `json:"player_name"`
}

// DecisionResponse is the normalized LLM answer.
type DecisionResponse struct {
	Action string `json:"action"`
	Amount int    `json:"amount,omitempty"`
	Reason string `json:"reason,omitempty"`
	Raw    string `json:"-"`
}

// DecisionOptions customises the OpenRouter request.
type DecisionOptions struct {
	Model string
}

type openRouterRequest struct {
	Model    string           `json:"model,omitempty"`
	Models   []string         `json:"models,omitempty"`
	Messages []openRouterChat `json:"messages"`
}

type openRouterChat struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openRouterResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// DecideAction sends an instructional prompt and extracts a structured action.
func (c *Client) DecideAction(ctx context.Context, req DecisionRequest, opts DecisionOptions) (*DecisionResponse, error) {
	if c == nil {
		return nil, errors.New("llm client is not initialized")
	}

	modelPref := parseModelPreference(opts.Model)
	if len(modelPref) == 0 {
		modelPref = parseModelPreference(c.DefaultModel)
	}
	if len(modelPref) == 0 {
		return nil, errors.New("no model configured for LLM request")
	}

	systemPrompt := `You are an advanced poker AI playing Texas Hold'em. ` +
		`You must output a strict JSON object with keys "action", "amount", and "reason". ` +
		`Allowed actions are "fold", "call", or "raise". For "raise", include the total contribution you will make this turn under "amount". ` +
		`Use the provided game state to reason carefully before deciding. Do not include any text outside the JSON object.`

	requestPayload := openRouterRequest{
		Model: modelPref[0],
		Messages: []openRouterChat{
			{Role: "system", Content: systemPrompt},
			{
				Role:    "user",
				Content: fmt.Sprintf("Player %s (#%d) turn. Game state:\n```json\n%s\n```", req.PlayerName, req.PlayerID, mustJSON(req.GameState)),
			},
		},
	}
	if len(modelPref) > 1 {
		requestPayload.Models = modelPref
	}

	payload, err := json.Marshal(requestPayload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.APIKey))
	httpReq.Header.Set("HTTP-Referer", "https://poker-arena.local")
	httpReq.Header.Set("X-Title", "Poker Arena")

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("openrouter error: status %d", resp.StatusCode)
	}

	var apiResp openRouterResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}
	if apiResp.Error != nil {
		return nil, errors.New(apiResp.Error.Message)
	}
	if len(apiResp.Choices) == 0 {
		return nil, errors.New("openrouter: empty response choices")
	}
	raw := apiResp.Choices[0].Message.Content

	var decision DecisionResponse
	if err := json.Unmarshal([]byte(raw), &decision); err != nil {
		return nil, fmt.Errorf("failed to parse LLM JSON: %w", err)
	}
	decision.Raw = raw
	return &decision, nil
}

func mustJSON(v any) string {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(data)
}

func parseModelPreference(input string) []string {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil
	}
	parts := strings.FieldsFunc(input, func(r rune) bool {
		switch {
		case r == ',', r == ';', r == '\n', r == '\r':
			return true
		case unicode.IsSpace(r):
			return true
		default:
			return false
		}
	})
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		out = append(out, token)
	}
	return out
}
