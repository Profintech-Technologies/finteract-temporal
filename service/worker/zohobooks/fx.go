package zohobooks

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
	registry.RegisterWorkflowWithOptions(ZohoBooksFetchWorkflow, workflow.RegisterOptions{Name: "ZOHO_BOOKS_FETCH"})
	registry.RegisterActivityWithOptions(c.activities.FetchData, activity.RegisterOptions{Name: "ZohoBooksFetchActivity"})
	return nil
}

func (c *workerComponent) DedicatedWorkerOptions(_ *namespace.Namespace) *workercommon.PerNSDedicatedWorkerOptions {
	return &workercommon.PerNSDedicatedWorkerOptions{
		Enabled: true,
	}
}
