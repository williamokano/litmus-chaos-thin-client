package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func GetExperimentStats(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetExperimentStats(ctx, o.ProjectID)
}

func GetExperimentRunStats(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetExperimentRunStats(ctx, o.ProjectID)
}

func GetInfrastructureStats(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetInfrastructureStats(ctx, o.ProjectID)
}
