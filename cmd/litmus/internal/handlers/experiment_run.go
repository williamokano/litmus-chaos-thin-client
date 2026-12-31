package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func ListExperimentRuns(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	request := litmus.ListExperimentRunsRequest{Filter: &litmus.ExperimentRunFilter{ExperimentName: o.Name, InfrastructureID: o.InfrastructureID}}
	if o.ExperimentID != "" {
		request.ExperimentIDs = []string{o.ExperimentID}
	}
	return c.ListExperimentRuns(ctx, o.ProjectID, request)
}

func GetExperimentRun(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	if o.NotifyID != "" {
		return c.FindExperimentRunByNotifyID(ctx, o.ProjectID, o.NotifyID)
	}
	return c.GetExperimentRun(ctx, o.ProjectID, o.RunID)
}

func StopExperimentRun(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.StopExperimentRun(ctx, o.ProjectID, o.ExperimentID, o.RunID)
}

func StopExperimentRuns(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.StopExperimentRuns(ctx, o.ProjectID, o.ExperimentID)
}

func DeleteExperimentRun(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeleteExperimentRun(ctx, o.ProjectID, o.ExperimentID, o.RunID)
}
