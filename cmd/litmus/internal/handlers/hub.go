package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func ListHubs(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListHubs(ctx, o.ProjectID, litmus.ListHubsRequest{
		Filter: &litmus.HubFilter{Name: o.Name, Description: o.Description, Tags: o.Tags},
	})
}

func GetHub(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetHub(ctx, o.ProjectID, o.HubID)
}

func CreateHub(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	spec, err := hubSpec(o)
	if err != nil {
		return nil, err
	}
	return c.CreateHub(ctx, o.ProjectID, spec)
}

func CreateRemoteHub(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.CreateRemoteHub(ctx, o.ProjectID, litmus.RemoteHubSpec{
		Name: o.Name, Description: o.Description, Tags: o.Tags, URL: o.URL,
	})
}

func UpdateHub(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	spec, err := hubSpec(o)
	if err != nil {
		return nil, err
	}
	return nil, c.UpdateHub(ctx, o.ProjectID, o.HubID, spec)
}

func SyncHub(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.SyncHub(ctx, o.ProjectID, o.HubID)
}

func DeleteHub(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeleteHub(ctx, o.ProjectID, o.HubID)
}

func ListFaults(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListFaults(ctx, o.ProjectID, o.HubID)
}

func GetFault(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetFault(ctx, o.ProjectID, o.HubID, o.Category, o.Name)
}

func ListPredefinedExperiments(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListPredefinedExperiments(ctx, o.ProjectID, o.HubID)
}

func GetPredefinedExperiment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetPredefinedExperiment(ctx, o.ProjectID, o.HubID, o.Name)
}

func GenerateSSHKey(ctx context.Context, c *litmus.Client, _ Options) (any, error) {
	return c.GenerateSSHKey(ctx)
}

func hubSpec(o Options) (litmus.HubSpec, error) {
	auth, err := gitAuth(o)
	return litmus.HubSpec{
		Name: o.Name, Description: o.Description, Tags: o.Tags, URL: o.URL, Branch: o.Branch, GitAuth: auth,
	}, err
}
