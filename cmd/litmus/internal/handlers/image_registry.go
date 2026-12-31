package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func GetImageRegistry(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetImageRegistry(ctx, o.ProjectID)
}

func UpdateImageRegistry(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.UpdateImageRegistry(ctx, o.ProjectID, litmus.ImageRegistrySpec{
		Name: o.Name, Repository: o.Repository, Type: litmus.ImageRegistryType(o.Kind), SecretName: o.Secret, SecretNamespace: o.Namespace,
	})
}
