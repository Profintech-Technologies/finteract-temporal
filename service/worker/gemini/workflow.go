package gemini

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func GeminiLLMWorkflow(ctx workflow.Context, input ExecutePromptInput) (ExecutePromptOutput, error) {
	opts := workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    time.Minute,
			MaximumAttempts:    3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, opts)

	var result ExecutePromptOutput
	var a *Activities
	err := workflow.ExecuteActivity(ctx, a.ExecutePrompt, input).Get(ctx, &result)
	return result, err
}
