package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func GetProbeHistory(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetProbeHistory(ctx, o.ProjectID, o.Name)
}

func ListProbeResults(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListProbeResults(ctx, o.ProjectID, o.RunID, o.Fault)
}
