package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func ListEnvironments(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListEnvironments(ctx, o.ProjectID, litmus.ListEnvironmentsRequest{Filter: &litmus.EnvironmentFilter{
		Name: o.Name, Description: o.Description, Type: litmus.EnvironmentType(o.Kind), Tags: o.Tags,
	}})
}

func GetEnvironment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetEnvironment(ctx, o.ProjectID, o.EnvironmentID)
}

func CreateEnvironment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.CreateEnvironment(ctx, o.ProjectID, litmus.CreateEnvironmentRequest{
		ID: o.EnvironmentID, Name: o.Name, Type: litmus.EnvironmentType(o.Kind), Description: o.Description, Tags: o.Tags,
	})
}

func UpdateEnvironment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.UpdateEnvironment(ctx, o.ProjectID, litmus.UpdateEnvironmentRequest{
		ID:          o.EnvironmentID,
		Name:        changed(o, "name", o.Name),
		Type:        changed(o, "type", litmus.EnvironmentType(o.Kind)),
		Description: changed(o, "description", o.Description),
		Tags:        o.Tags,
	})
}

func DeleteEnvironment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeleteEnvironment(ctx, o.ProjectID, o.EnvironmentID)
}
