package zohobooks

import (
	"time"

	"go.temporal.io/sdk/workflow"
)

func ZohoBooksFetchWorkflow(ctx workflow.Context, input FetchInput) (FetchOutput, error) {
	opts := workflow.ActivityOptions{
		StartToCloseTimeout: 1 * time.Minute,
	}
	ctx = workflow.WithActivityOptions(ctx, opts)

	var result FetchOutput
	var a *Activities
	err := workflow.ExecuteActivity(ctx, a.FetchData, input).Get(ctx, &result)
	return result, err
}
