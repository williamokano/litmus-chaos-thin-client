package litmus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"strconv"
)

// ErrNotConnected is returned by operations that need the agent of an infrastructure when
// it is not connected.
var ErrNotConnected = errors.New("the infrastructure is not connected")

// InfrastructureEvent tells that an infrastructure was registered, connected or
// disconnected.
type InfrastructureEvent struct {
	ID          string `json:"eventID"`
	Type        string `json:"eventType"`
	Name        string `json:"eventName"`
	Description string `json:"description"`
	// Infrastructure may be out of date. Use [Client.GetInfrastructure] for its state.
	Infrastructure InfrastructureRef `json:"infra"`
}

// WatchInfrastructures returns the events of the infrastructures of a project as they
// happen. It goes on until ctx is done, the caller stops iterating, or an error, which is
// the last thing it returns.
func (c *Client) WatchInfrastructures(ctx context.Context, projectID string) iter.Seq2[InfrastructureEvent, error] {
	return func(yield func(InfrastructureEvent, error) bool) {
		if err := require("project ID", projectID); err != nil {
			yield(InfrastructureEvent{}, err)
			return
		}
		for event, err := range c.subscribe[InfrastructureEvent](ctx, "getInfraEvents", `subscription ($projectID: String!) {
			getInfraEvents(projectID: $projectID) {
				eventID eventType eventName description
				infra { infraID name environmentID isActive }
			}
		}`, map[string]any{"projectID": projectID}) {
			if err != nil {
				err = fmt.Errorf("watch infrastructures of project %s: %w", projectID, err)
			}
			if !yield(event, err) {
				return
			}
		}
	}
}

// PodLogsRequest selects the pods of a step of an experiment run. The execution data of
// the run has all the values. InfrastructureID, RunID, Pod and Namespace are mandatory.
type PodLogsRequest struct {
	InfrastructureID string `json:"infraID"`
	RunID            string `json:"experimentRunID"`
	// Pod and Namespace locate the pod of the step.
	Pod       string `json:"podName"`
	Namespace string `json:"podNamespace"`
	// StepType is the type of the step. The logs of the fault only come with "ChaosEngine".
	StepType string `json:"podType"`
	// FaultPod, RunnerPod and FaultNamespace locate the pods that inject the fault.
	FaultPod       string `json:"expPod,omitzero"`
	RunnerPod      string `json:"runnerPod,omitzero"`
	FaultNamespace string `json:"chaosNamespace,omitzero"`
}

// PodLogs holds the logs of a step of an experiment run. Litmus replaces the double quotes
// in them with single ones.
type PodLogs struct {
	// Step is the log of the pod of the step.
	Step string `json:"mainLogs"`
	// Fault has the logs of the pods that inject the fault, by pod name.
	Fault map[string]string `json:"chaosLogs"`
}

// GetPodLogs returns the logs of a step of an experiment run, while its pods exist.
func (c *Client) GetPodLogs(ctx context.Context, request PodLogsRequest) (*PodLogs, error) {
	if err := require("infrastructure ID", request.InfrastructureID, "experiment run ID", request.RunID, "pod", request.Pod, "namespace", request.Namespace); err != nil {
		return nil, err
	}
	answer, err := c.ask[struct {
		Log string `json:"log"`
	}](ctx, "getPodLog", `subscription ($request: PodLogRequest!) {
		getPodLog(request: $request) { log }
	}`, map[string]any{"request": request})
	if err == nil && answer.Log == "INFRA ERROR : INFRA NOT CONNECTED" {
		err = ErrNotConnected
	}
	if err != nil {
		return nil, fmt.Errorf("get logs of pod %s: %w", request.Pod, err)
	}
	var logs PodLogs
	if err := json.Unmarshal([]byte(answer.Log), &logs); err != nil {
		return nil, fmt.Errorf("get logs of pod %s: %q", request.Pod, answer.Log)
	}
	logs.Step = unescape(logs.Step)
	for pod, log := range logs.Fault {
		logs.Fault[pod] = unescape(log)
	}
	return &logs, nil
}

// unescape undoes the escaping that the agent adds to logs.
func unescape(log string) string {
	if plain, err := strconv.Unquote(`"` + log + `"`); err == nil {
		return plain
	}
	return log
}

// ListNamespaces lists the namespaces that an infrastructure can reach.
func (c *Client) ListNamespaces(ctx context.Context, infrastructureID string) ([]string, error) {
	if err := require("infrastructure ID", infrastructureID); err != nil {
		return nil, err
	}
	answer, err := c.ask[struct {
		Namespaces []struct {
			Name string `json:"name"`
		} `json:"kubeNamespace"`
	}](ctx, "getKubeNamespace", `subscription ($request: KubeNamespaceRequest!) {
		getKubeNamespace(request: $request) { kubeNamespace { name } }
	}`, map[string]any{"request": map[string]string{"infraID": infrastructureID}})
	// There is always one, so none means that nobody answered.
	if err == nil && len(answer.Namespaces) == 0 {
		err = ErrNotConnected
	}
	if err != nil {
		return nil, fmt.Errorf("list namespaces of infrastructure %s: %w", infrastructureID, err)
	}
	names := make([]string, len(answer.Namespaces))
	for i, namespace := range answer.Namespaces {
		names[i] = namespace.Name
	}
	return names, nil
}

// KubernetesResource names a type of Kubernetes object, such as {"apps", "v1", "deployments"}.
// Group is empty for the core ones, such as pods.
type KubernetesResource struct {
	Group    string `json:"group"`
	Version  string `json:"version"`
	Resource string `json:"resource"`
}

// KubernetesObject is an object in the cluster of an infrastructure.
type KubernetesObject struct {
	Name string `json:"name"`
	// Labels are in the form "key=value".
	Labels []string `json:"labels"`
}

// ListKubernetesObjects lists the objects of a type in a namespace of the cluster of an
// infrastructure, for example to choose the target of a fault. The list is also empty when
// the agent has no permission to read them.
func (c *Client) ListKubernetesObjects(ctx context.Context, infrastructureID, namespace string, resource KubernetesResource) ([]KubernetesObject, error) {
	if err := require("infrastructure ID", infrastructureID, "namespace", namespace, "version", resource.Version, "resource", resource.Resource); err != nil {
		return nil, err
	}
	answer, err := c.ask[struct {
		Object struct {
			Namespace string             `json:"namespace"`
			Data      []KubernetesObject `json:"data"`
		} `json:"kubeObj"`
	}](ctx, "getKubeObject", `subscription ($request: KubeObjectRequest!) {
		getKubeObject(request: $request) { kubeObj { namespace data { name labels } } }
	}`, map[string]any{"request": map[string]any{
		"infraID": infrastructureID, "namespace": namespace, "objectType": "kubeobject", "kubeObjRequest": resource,
	}})
	// Agents answer with their own namespace.
	if err == nil && answer.Object.Namespace == "" {
		err = ErrNotConnected
	}
	if err != nil {
		return nil, fmt.Errorf("list %s of infrastructure %s: %w", resource.Resource, infrastructureID, err)
	}
	return answer.Object.Data, nil
}
