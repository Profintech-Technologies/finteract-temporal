package gdrive

import (
	"errors"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

var (
	activityRetryPolicy = temporal.RetryPolicy{
		InitialInterval:    10 * time.Second,
		BackoffCoefficient: 1.7,
		MaximumInterval:    time.Minute,
		MaximumAttempts:    5,
	}

	activityOptions = workflow.ActivityOptions{
		ScheduleToStartTimeout: time.Minute,
		StartToCloseTimeout:    5 * time.Minute,
		HeartbeatTimeout:       30 * time.Second,
		RetryPolicy:            &activityRetryPolicy,
	}
)

func FetchWorkflow(ctx workflow.Context, input FetchInput) (FetchOutput, error) {
	input, err := input.validate()
	if err != nil {
		return FetchOutput{}, err
	}

	var output FetchOutput
	ctx = workflow.WithActivityOptions(ctx, activityOptions)
	if err := workflow.ExecuteActivity(ctx, FetchActivityName, input).Get(ctx, &output); err != nil {
		return FetchOutput{}, err
	}
	return output, nil
}

func OAuthURLWorkflow(ctx workflow.Context, input OAuthURLInput) (OAuthURLResult, error) {
	input = input.validate()
	if input.GDriveConnectionID == "" {
		return OAuthURLResult{}, errors.New("gdriveConnectionId is required")
	}

	var output OAuthURLResult
	ctx = workflow.WithActivityOptions(ctx, activityOptions)
	if err := workflow.ExecuteActivity(ctx, GenerateOAuthURLActivityName, input).Get(ctx, &output); err != nil {
		return OAuthURLResult{}, err
	}
	return output, nil
}
