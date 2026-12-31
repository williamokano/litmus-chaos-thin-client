package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func WatchInfrastructures(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.WatchInfrastructures(ctx, o.ProjectID), nil
}

func GetPodLogs(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetPodLogs(ctx, litmus.PodLogsRequest{
		InfrastructureID: o.InfrastructureID, RunID: o.RunID, Pod: o.Pod, Namespace: o.Namespace, StepType: o.Kind,
		FaultPod: o.FaultPod, RunnerPod: o.RunnerPod, FaultNamespace: o.FaultNamespace,
	})
}

func ListNamespaces(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListNamespaces(ctx, o.InfrastructureID)
}

func ListKubernetesObjects(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListKubernetesObjects(ctx, o.InfrastructureID, o.Namespace, litmus.KubernetesResource{
		Group: o.Group, Version: o.Version, Resource: o.Resource,
	})
}
