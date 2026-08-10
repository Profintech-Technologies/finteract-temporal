package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

type Activities struct {
	getenv func(string) string
}

func NewActivities() *Activities {
	return &Activities{getenv: os.Getenv}
}

type ExecutePromptInput struct {
	ConnectionID string `json:"connectionId"`
	Model        string `json:"model"`
	Prompt       string `json:"prompt"`
	JSONOutput   bool   `json:"jsonOutput"`
}

type ExecutePromptOutput struct {
	Response string `json:"response"`
}

var httpClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	},
}

func (a *Activities) ExecutePrompt(ctx context.Context, input ExecutePromptInput) (ExecutePromptOutput, error) {
	startTime := time.Now()
	info := activity.GetInfo(ctx)
	logger := activity.GetLogger(ctx)

	workflowID := info.WorkflowExecution.ID
	activityID := info.ActivityID
	retryCount := info.Attempt

	apiKey := strings.TrimSpace(a.getenv("CONDUCTOR_GEMINI_API_KEY"))
	if apiKey == "" {
		err := errors.New("missing Gemini API key")
		logger.Error("Gemini API key is not configured", "workflowID", workflowID, "activityID", activityID)
		return ExecutePromptOutput{}, temporal.NewNonRetryableApplicationError("missing Gemini API key", "ConfigurationError", err)
	}

	model := input.Model
	if model == "" {
		model = "gemini-2.5-flash"
	}

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, apiKey)

	reqBody := map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]any{
					{"text": input.Prompt},
				},
			},
		},
	}

	if input.JSONOutput {
		reqBody["generationConfig"] = map[string]any{
			"responseMimeType": "application/json",
		}
	}

	reqBytes, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		logger.Error("Failed to create request for Gemini API", "error", err, "workflowID", workflowID, "activityID", activityID)
		return ExecutePromptOutput{}, temporal.NewNonRetryableApplicationError("failed to create request", "RequestCreationError", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	latency := time.Since(startTime)

	if err != nil {
		logger.Error("Gemini API request failed", "error", err, "workflowID", workflowID, "activityID", activityID, "latency", latency.String(), "retryCount", retryCount)
		return ExecutePromptOutput{}, err // Standard retryable network error
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	httpStatus := resp.StatusCode

	logger.Info("Gemini API response received",
		"workflowID", workflowID,
		"activityID", activityID,
		"latency", latency.String(),
		"httpStatus", httpStatus,
		"retryCount", retryCount,
	)

	if httpStatus < 200 || httpStatus >= 300 {
		apiErr := fmt.Errorf("Gemini API error: %s", string(bodyBytes))
		switch httpStatus {
		case http.StatusBadRequest:
			return ExecutePromptOutput{}, temporal.NewNonRetryableApplicationError("validation error from Gemini API", "ValidationError", apiErr)
		case http.StatusUnauthorized:
			return ExecutePromptOutput{}, temporal.NewNonRetryableApplicationError("unauthorized access to Gemini API", "AuthenticationError", apiErr)
		case http.StatusForbidden:
			return ExecutePromptOutput{}, temporal.NewNonRetryableApplicationError("forbidden access to Gemini API", "AuthorizationError", apiErr)
		case http.StatusTooManyRequests:
			return ExecutePromptOutput{}, fmt.Errorf("rate limited by Gemini API (retryable): %w", apiErr)
		default:
			return ExecutePromptOutput{}, fmt.Errorf("internal server error from Gemini API (retryable): %w", apiErr)
		}
	}

	var resData map[string]any
	if err := json.Unmarshal(bodyBytes, &resData); err != nil {
		logger.Error("Failed to parse Gemini API JSON response", "error", err, "workflowID", workflowID, "activityID", activityID)
		return ExecutePromptOutput{}, temporal.NewNonRetryableApplicationError("json unmarshal failed", "JSONParseError", err)
	}

	var outText string
	if cands, ok := resData["candidates"].([]any); ok && len(cands) > 0 {
		if cand, ok := cands[0].(map[string]any); ok {
			if content, ok := cand["content"].(map[string]any); ok {
				if parts, ok := content["parts"].([]any); ok && len(parts) > 0 {
					if part, ok := parts[0].(map[string]any); ok {
						outText, _ = part["text"].(string)
					}
				}
			}
		}
	}

	return ExecutePromptOutput{Response: outText}, nil
}
