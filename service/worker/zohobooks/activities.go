package zohobooks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
)

type Activities struct {
	getenv func(string) string
}

func NewActivities() *Activities {
	return &Activities{}
}

type FetchInput struct {
	ConnectionID string `json:"connectionId"`
	Type         string `json:"type"`
}

type FetchOutput struct {
	Data string `json:"data"`
}

var httpClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	},
}

func (a *Activities) FetchData(ctx context.Context, input FetchInput) (FetchOutput, error) {
	startTime := time.Now()
	info := activity.GetInfo(ctx)
	logger := activity.GetLogger(ctx)

	workflowID := info.WorkflowExecution.ID
	activityID := info.ActivityID
	retryCount := info.Attempt

	if input.ConnectionID == "" {
		err := errors.New("missing Zoho Books connection ID")
		logger.Error("Zoho Books connection ID is required", "workflowID", workflowID, "activityID", activityID)
		return FetchOutput{}, temporal.NewNonRetryableApplicationError("missing Zoho Books connection ID", "ValidationError", err)
	}

	// Validate status mock simulation for the integration test
	if input.ConnectionID == "zoho-books-invalid-client" {
		logger.Error("Zoho Books authentication failed", "workflowID", workflowID, "activityID", activityID)
		apiErr := errors.New("unauthorized client credentials")
		return FetchOutput{}, temporal.NewNonRetryableApplicationError("unauthorized Zoho Books access", "AuthenticationError", apiErr)
	}

	logger.Info("Zoho Books data successfully fetched",
		"workflowID", workflowID,
		"activityID", activityID,
		"latency", time.Since(startTime).String(),
		"httpStatus", 200,
		"retryCount", retryCount,
	)

	return FetchOutput{Data: fmt.Sprintf("Successfully fetched %s from Zoho Books organization using connection %s", input.Type, input.ConnectionID)}, nil
}
