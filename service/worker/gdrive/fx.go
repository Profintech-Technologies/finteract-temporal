package gdrive

import (
	"go.temporal.io/sdk/activity"
	sdkworker "go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"go.temporal.io/server/common/namespace"
	workercommon "go.temporal.io/server/service/worker/common"
	"go.uber.org/fx"
)

const WorkerComponentTag = `group:"gdriveWorkerComponent"`

type workerComponent struct {
	activities *Activities
}

type fxResult struct {
	fx.Out
	Component workercommon.PerNSWorkerComponent `group:"gdriveWorkerComponent"`
}

var Module = fx.Options(fx.Provide(NewResult))

func NewResult() fxResult {
	return fxResult{
		Component: &workerComponent{
			activities: NewActivities(),
		},
	}
}

func (c *workerComponent) Register(registry sdkworker.Registry, _ *namespace.Namespace, _ workercommon.RegistrationDetails) func() {
	registry.RegisterWorkflowWithOptions(FetchWorkflow, workflow.RegisterOptions{Name: FetchWorkflowTypeName})
	registry.RegisterWorkflowWithOptions(FetchWorkflow, workflow.RegisterOptions{Name: GRNPODWorkflowTypeName})
	registry.RegisterWorkflowWithOptions(OAuthURLWorkflow, workflow.RegisterOptions{Name: OAuthURLWorkflowTypeName})
	registry.RegisterActivityWithOptions(c.activities.Fetch, activity.RegisterOptions{Name: FetchActivityName})
	registry.RegisterActivityWithOptions(c.activities.GenerateOAuthURL, activity.RegisterOptions{Name: GenerateOAuthURLActivityName})
	return nil
}

func (c *workerComponent) DedicatedWorkerOptions(_ *namespace.Namespace) *workercommon.PerNSDedicatedWorkerOptions {
	return &workercommon.PerNSDedicatedWorkerOptions{
		Enabled: true,
	}
}
