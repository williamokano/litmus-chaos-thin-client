package litmus

import (
	"context"
	"fmt"
)

// ProbeType is what a probe uses to check the system.
type ProbeType string

// Types a probe can have.
const (
	ProbeTypeHTTP       ProbeType = "httpProbe"
	ProbeTypeCommand    ProbeType = "cmdProbe"
	ProbeTypePrometheus ProbeType = "promProbe"
	ProbeTypeKubernetes ProbeType = "k8sProbe"
)

// ProbeMode is when a probe runs, relative to the fault it is attached to.
type ProbeMode string

// Modes a probe can run in.
const (
	ProbeModeStartOfTest ProbeMode = "SOT"
	ProbeModeEndOfTest   ProbeMode = "EOT"
	ProbeModeEdge        ProbeMode = "Edge" // both start and end
	ProbeModeContinuous  ProbeMode = "Continuous"
	ProbeModeOnChaos     ProbeMode = "OnChaos"
)

// Probe checks a hypothesis about the system while a fault runs. Its name
// identifies it in the project.
type Probe struct {
	Audit
	ProbeSpec
	ProjectID string    `json:"projectID"`
	Type      ProbeType `json:"type"`
	// ReferencedBy counts the faults that ran it. Only [Client.ListProbes] sets it.
	ReferencedBy int `json:"referencedBy"`
}

// ProbeSpec is the part of a probe that can be written. Name is mandatory, and so
// is exactly one of HTTP, Command, Prometheus and Kubernetes, which sets the type.
type ProbeSpec struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Tags        []string         `json:"tags,omitzero"`
	HTTP        *HTTPProbe       `json:"kubernetesHTTPProperties,omitzero"`
	Command     *CommandProbe    `json:"kubernetesCMDProperties,omitzero"`
	Prometheus  *PrometheusProbe `json:"promProperties,omitzero"`
	Kubernetes  *KubernetesProbe `json:"k8sProperties,omitzero"`
}

// ProbeSettings are common to all types of probe. Durations have a unit, such as
// "5s". Timeout and Interval are mandatory.
type ProbeSettings struct {
	Timeout           string `json:"probeTimeout"`
	Interval          string `json:"interval"`
	Attempts          int    `json:"attempt,omitzero"`
	Retries           int    `json:"retry,omitzero"`
	PollingInterval   string `json:"probePollingInterval,omitzero"`
	InitialDelay      string `json:"initialDelay,omitzero"`
	EvaluationTimeout string `json:"evaluationTimeout,omitzero"`
	StopOnFailure     bool   `json:"stopOnFailure"`
}

const probeSettingsFields = `probeTimeout interval attempt retry probePollingInterval initialDelay evaluationTimeout stopOnFailure `

// HTTPProbe checks the response of a URL.
type HTTPProbe struct {
	ProbeSettings
	URL                string     `json:"url"`
	Method             HTTPMethod `json:"method"`
	InsecureSkipVerify bool       `json:"insecureSkipVerify"`
}

// HTTPMethod is the request an [HTTPProbe] makes: one of Get and Post.
type HTTPMethod struct {
	Get  *HTTPGet  `json:"get,omitzero"`
	Post *HTTPPost `json:"post,omitzero"`
}

// HTTPGet compares the status of a GET request. Criteria is an operator, such as
// "==", or "oneOf" for a list of codes.
type HTTPGet struct {
	Criteria     string `json:"criteria"`
	ResponseCode string `json:"responseCode"`
}

// HTTPPost compares the status of a POST request, like [HTTPGet].
//
// Litmus stores ContentType, Body and BodyPath but never returns them. Set them
// again before updating a probe that was read, or they are lost.
type HTTPPost struct {
	Criteria     string `json:"criteria"`
	ResponseCode string `json:"responseCode"`
	ContentType  string `json:"contentType,omitzero"`
	Body         string `json:"body,omitzero"`
	BodyPath     string `json:"bodyPath,omitzero"`
}

// Comparator checks an output. Type is "string", "int" or "float", and Criteria an
// operator that suits it, such as "contains" or ">=".
type Comparator struct {
	Type     string `json:"type"`
	Criteria string `json:"criteria"`
	Value    string `json:"value"`
}

// CommandProbe checks the output of a shell command.
type CommandProbe struct {
	ProbeSettings
	Command    string     `json:"command"`
	Comparator Comparator `json:"comparator"`
	// Source is a JSON object that describes the pod to run the command in, such as
	// {"image":"busybox"}. Without it, the command runs in the pod of the fault.
	Source string `json:"source,omitzero"`
}

// PrometheusProbe checks the result of a Prometheus query. QueryPath is a file with
// the query, as an alternative to Query.
type PrometheusProbe struct {
	ProbeSettings
	Endpoint   string     `json:"endpoint"`
	Query      string     `json:"query,omitzero"`
	QueryPath  string     `json:"queryPath,omitzero"`
	Comparator Comparator `json:"comparator"`
}

// KubernetesProbe acts on Kubernetes resources. Operation is "present", "absent",
// "create" or "delete".
type KubernetesProbe struct {
	// Litmus ignores the InitialDelay of this type of probe.
	ProbeSettings
	Group         string `json:"group,omitzero"`
	Version       string `json:"version"`
	Resource      string `json:"resource"`
	Namespace     string `json:"namespace,omitzero"`
	ResourceNames string `json:"resourceNames,omitzero"`
	FieldSelector string `json:"fieldSelector,omitzero"`
	LabelSelector string `json:"labelSelector,omitzero"`
	Operation     string `json:"operation"`
}

const probeFields = `{
	projectID name description tags type referencedBy
	kubernetesHTTPProperties { ` + probeSettingsFields + ` url insecureSkipVerify method {
		get { criteria responseCode }
		post { criteria responseCode contentType body bodyPath }
	} }
	kubernetesCMDProperties { ` + probeSettingsFields + ` command source comparator { type criteria value } }
	promProperties { ` + probeSettingsFields + ` endpoint query queryPath comparator { type criteria value } }
	k8sProperties { ` + probeSettingsFields + ` group version resource namespace resourceNames fieldSelector labelSelector operation }
	createdAt createdBy { userID username email }
	updatedAt updatedBy { userID username email }
}`

type probeRequest struct {
	ProbeSpec
	Type               ProbeType `json:"type"`
	InfrastructureType string    `json:"infrastructureType"`
}

func (s ProbeSpec) request() (probeRequest, error) {
	request := probeRequest{ProbeSpec: s, InfrastructureType: "Kubernetes"}
	if err := require("probe name", s.Name); err != nil {
		return request, err
	}
	types := 0
	for kind, isSet := range map[ProbeType]bool{
		ProbeTypeHTTP: s.HTTP != nil, ProbeTypeCommand: s.Command != nil,
		ProbeTypePrometheus: s.Prometheus != nil, ProbeTypeKubernetes: s.Kubernetes != nil,
	} {
		if isSet {
			request.Type = kind
			types++
		}
	}
	if types != 1 {
		return request, fmt.Errorf("%w: exactly one of HTTP, Command, Prometheus and Kubernetes", ErrMissingArgument)
	}
	return request, nil
}

// CreateProbe adds a probe to a project.
func (c *Client) CreateProbe(ctx context.Context, projectID string, spec ProbeSpec) (*Probe, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	request, err := spec.request()
	if err != nil {
		return nil, err
	}
	probe, err := c.graphql[Probe](ctx, "addProbe", `mutation ($projectID: ID!, $request: ProbeRequest!) {
		addProbe(projectID: $projectID, request: $request) `+probeFields+`
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return nil, fmt.Errorf("create probe %q in project %s: %w", spec.Name, projectID, err)
	}
	return &probe, nil
}

// GetProbe returns a probe by name.
func (c *Client) GetProbe(ctx context.Context, projectID, name string) (*Probe, error) {
	if err := require("project ID", projectID, "probe name", name); err != nil {
		return nil, err
	}
	probe, err := c.graphql[Probe](ctx, "getProbe", `query ($projectID: ID!, $probeName: ID!) {
		getProbe(projectID: $projectID, probeName: $probeName) `+probeFields+`
	}`, map[string]any{"projectID": projectID, "probeName": name})
	if err != nil {
		return nil, fmt.Errorf("get probe %q of project %s: %w", name, projectID, err)
	}
	return &probe, nil
}

// ListProbesRequest filters probes. The zero value returns all of them.
type ListProbesRequest struct {
	// Names are exact, while NamePattern is a case-sensitive regular expression.
	Names       []string
	NamePattern string
	Types       []ProbeType
}

// ListProbes lists the probes of a project.
func (c *Client) ListProbes(ctx context.Context, projectID string, request ListProbesRequest) ([]Probe, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	filter := struct {
		Name  string      `json:"name,omitzero"`
		Types []ProbeType `json:"type,omitzero"`
	}{request.NamePattern, request.Types}
	probes, err := c.graphql[[]Probe](ctx, "listProbes", `query ($projectID: ID!, $names: [ID!], $filter: ProbeFilterInput) {
		listProbes(projectID: $projectID, probeNames: $names, filter: $filter) `+probeFields+`
	}`, map[string]any{"projectID": projectID, "names": request.Names, "filter": filter})
	if err != nil {
		return nil, fmt.Errorf("list probes of project %s: %w", projectID, err)
	}
	return probes, nil
}

// UpdateProbe replaces the probe with the name in spec, including the fields that
// are not set. The type of a probe cannot change.
func (c *Client) UpdateProbe(ctx context.Context, projectID string, spec ProbeSpec) error {
	if err := require("project ID", projectID); err != nil {
		return err
	}
	request, err := spec.request()
	if err != nil {
		return err
	}
	_, err = c.graphql[string](ctx, "updateProbe", `mutation ($projectID: ID!, $request: ProbeRequest!) {
		updateProbe(projectID: $projectID, request: $request)
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return fmt.Errorf("update probe %q of project %s: %w", spec.Name, projectID, err)
	}
	return nil
}

// DeleteProbe deletes a probe.
func (c *Client) DeleteProbe(ctx context.Context, projectID, name string) error {
	if err := require("project ID", projectID, "probe name", name); err != nil {
		return err
	}
	_, err := c.graphql[bool](ctx, "deleteProbe", `mutation ($projectID: ID!, $probeName: ID!) {
		deleteProbe(projectID: $projectID, probeName: $probeName)
	}`, map[string]any{"projectID": projectID, "probeName": name})
	if err != nil {
		return fmt.Errorf("delete probe %q of project %s: %w", name, projectID, err)
	}
	return nil
}

// GetProbeManifest returns a probe the way a ChaosEngine declares it. Litmus writes
// it as JSON, which is also valid YAML.
func (c *Client) GetProbeManifest(ctx context.Context, projectID, name string, mode ProbeMode) (string, error) {
	if err := require("project ID", projectID, "probe name", name, "probe mode", string(mode)); err != nil {
		return "", err
	}
	manifest, err := c.graphql[string](ctx, "getProbeYAML", `query ($projectID: ID!, $request: GetProbeYAMLRequest!) {
		getProbeYAML(projectID: $projectID, request: $request)
	}`, map[string]any{"projectID": projectID, "request": map[string]any{"probeName": name, "mode": mode}})
	if err != nil {
		return "", fmt.Errorf("get manifest of probe %q: %w", name, err)
	}
	return manifest, nil
}
