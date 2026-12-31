package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func GetAgentVersions(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetAgentVersions(ctx, o.ProjectID)
}

func ListInfrastructures(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListInfrastructures(ctx, o.ProjectID, litmus.ListInfrastructuresRequest{Filter: &litmus.InfrastructureFilter{
		Name: o.Name, Description: o.Description, Scope: litmus.InfrastructureScope(o.Scope), Tags: o.Tags,
	}})
}

func GetInfrastructure(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetInfrastructure(ctx, o.ProjectID, o.InfrastructureID)
}

func RegisterInfrastructure(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.RegisterInfrastructure(ctx, o.ProjectID, litmus.RegisterInfrastructureRequest{
		Name: o.Name, EnvironmentID: o.EnvironmentID, Scope: litmus.InfrastructureScope(o.Scope),
		Description: o.Description, Tags: o.Tags, Namespace: o.Namespace, ServiceAccount: o.ServiceAccount,
	})
}

func GetInfrastructureManifest(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetInfrastructureManifest(ctx, o.ProjectID, o.InfrastructureID)
}

func DeleteInfrastructure(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeleteInfrastructure(ctx, o.ProjectID, o.InfrastructureID)
}

func ServerVersion(ctx context.Context, c *litmus.Client, _ Options) (any, error) {
	return c.ServerVersion(ctx)
}
