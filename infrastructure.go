package litmus

import (
	"cmp"
	"context"
	"fmt"
)

// InfrastructureScope is how much of a cluster an infrastructure can act on.
type InfrastructureScope string

// Scopes an infrastructure can have.
const (
	InfrastructureScopeCluster   InfrastructureScope = "cluster"
	InfrastructureScopeNamespace InfrastructureScope = "namespace"
)

// Infrastructure is a Kubernetes cluster, or a namespace of one, where an agent
// runs experiments.
type Infrastructure struct {
	Audit
	ProjectID      string              `json:"projectID"`
	EnvironmentID  string              `json:"environmentID"`
	ID             string              `json:"infraID"`
	Name           string              `json:"name"`
	Description    string              `json:"description"`
	Tags           []string            `json:"tags"`
	PlatformName   string              `json:"platformName"`
	Scope          InfrastructureScope `json:"infraScope"`
	Namespace      string              `json:"infraNamespace"`
	ServiceAccount string              `json:"serviceAccount"`
	// IsConfirmed is true once the agent has connected for the first time.
	IsConfirmed bool `json:"isInfraConfirmed"`
	// IsActive is true while the agent is connected. Experiments need it.
	IsActive bool `json:"isActive"`
	// Version is empty until the agent connects.
	Version        string `json:"version"`
	Experiments    int    `json:"noOfExperiments"`
	ExperimentRuns int    `json:"noOfExperimentRuns"`
}

const infrastructureFields = `{
	projectID environmentID infraID name description tags platformName infraScope
	infraNamespace serviceAccount isInfraConfirmed isActive version
	noOfExperiments noOfExperimentRuns isRemoved
	createdAt createdBy { userID username email }
	updatedAt updatedBy { userID username email }
}`

// Toleration lets the agent run on tainted nodes, as in a pod specification.
type Toleration struct {
	Key      string `json:"key,omitzero"`
	Operator string `json:"operator,omitzero"`
	Value    string `json:"value,omitzero"`
	Effect   string `json:"effect,omitzero"`
	Seconds  *int   `json:"tolerationSeconds,omitzero"`
}

// RegisterInfrastructureRequest describes a new infrastructure. Name,
// EnvironmentID and Scope are mandatory.
type RegisterInfrastructureRequest struct {
	Name          string              `json:"name"`
	EnvironmentID string              `json:"environmentID"`
	Scope         InfrastructureScope `json:"infraScope"`
	Description   string              `json:"description"`
	Tags          []string            `json:"tags,omitzero"`
	// PlatformName is informative, such as "AWS". It is "Others" by default.
	PlatformName string `json:"platformName"`
	// Namespace and ServiceAccount are "litmus" by default. The manifest creates
	// them unless they are said to exist.
	Namespace            string `json:"infraNamespace"`
	NamespaceExists      bool   `json:"infraNsExists"`
	ServiceAccount       string `json:"serviceAccount"`
	ServiceAccountExists bool   `json:"infraSaExists"`
	// SkipTLSVerify makes the agent accept any certificate of the control plane.
	SkipTLSVerify bool `json:"skipSsl"`
	// NodeSelector has the form "key1=value1,key2=value2".
	NodeSelector string       `json:"nodeSelector,omitzero"`
	Tolerations  []Toleration `json:"tolerations,omitzero"`
}

// InfrastructureRegistration is the result of registering an infrastructure.
type InfrastructureRegistration struct {
	ID   string `json:"infraID"`
	Name string `json:"name"`
	// Token and Manifest hold credentials of the agent.
	Token string `json:"token"`
	// Manifest is the YAML that installs the agent, ready for kubectl apply.
	Manifest string `json:"manifest"`
}

// InfrastructureFilter keeps the infrastructures that match every field that is set.
type InfrastructureFilter struct {
	// Name and Description are case-insensitive regular expressions.
	Name         string              `json:"name,omitzero"`
	Description  string              `json:"description,omitzero"`
	PlatformName string              `json:"platformName,omitzero"`
	Scope        InfrastructureScope `json:"infraScope,omitzero"`
	IsActive     *bool               `json:"isActive,omitzero"`
	Tags         []string            `json:"tags,omitzero"`
}

// ListInfrastructuresRequest filters and pages infrastructures. The zero value
// returns all of them.
type ListInfrastructuresRequest struct {
	IDs            []string              `json:"infraIDs,omitzero"`
	EnvironmentIDs []string              `json:"environmentIDs,omitzero"`
	Pagination     *Pagination           `json:"pagination,omitzero"`
	Filter         *InfrastructureFilter `json:"filter,omitzero"`
}

// InfrastructureList is a page of infrastructures. Total counts every match, not
// just the page.
type InfrastructureList struct {
	Infrastructures []Infrastructure `json:"infras"`
	Total           int              `json:"totalNoOfInfras"`
}

// RegisterInfrastructure adds an infrastructure to an environment. It becomes
// active once the returned manifest is applied to the cluster and its agent
// connects back.
//
// Agents connect to the address in the CHAOS_GRAPH_QL_ENDPOINT variable of the GraphQL
// server, which by default only works in the cluster that runs Litmus. If the variable
// is empty, they use the host given to [New].
func (c *Client) RegisterInfrastructure(ctx context.Context, projectID string, request RegisterInfrastructureRequest) (*InfrastructureRegistration, error) {
	err := require("project ID", projectID, "infrastructure name", request.Name,
		"environment ID", request.EnvironmentID, "scope", string(request.Scope))
	if err != nil {
		return nil, err
	}
	// The schema says these are optional, but the server fails without them.
	request.PlatformName = cmp.Or(request.PlatformName, "Others")
	request.Namespace = cmp.Or(request.Namespace, "litmus")
	request.ServiceAccount = cmp.Or(request.ServiceAccount, "litmus")

	registration, err := c.graphql[InfrastructureRegistration](ctx, "registerInfra", `mutation ($projectID: ID!, $request: RegisterInfraRequest!) {
		registerInfra(projectID: $projectID, request: $request) { infraID name token manifest }
	}`, map[string]any{"projectID": projectID, "request": struct {
		RegisterInfrastructureRequest
		Type string `json:"infrastructureType"`
	}{request, "Kubernetes"}})
	if err != nil {
		return nil, fmt.Errorf("register infrastructure %q in project %s: %w", request.Name, projectID, err)
	}
	return &registration, nil
}

// GetInfrastructure returns an infrastructure by ID.
func (c *Client) GetInfrastructure(ctx context.Context, projectID, infrastructureID string) (*Infrastructure, error) {
	if err := require("project ID", projectID, "infrastructure ID", infrastructureID); err != nil {
		return nil, err
	}
	// The server has a query for a single one, but it leaves mandatory fields out.
	list, err := c.ListInfrastructures(ctx, projectID, ListInfrastructuresRequest{IDs: []string{infrastructureID}})
	if err != nil {
		return nil, err
	}
	if len(list.Infrastructures) == 0 {
		return nil, fmt.Errorf("get infrastructure %s of project %s: %w", infrastructureID, projectID, ErrNotFound)
	}
	return &list.Infrastructures[0], nil
}

// ListInfrastructures lists the infrastructures of a project.
func (c *Client) ListInfrastructures(ctx context.Context, projectID string, request ListInfrastructuresRequest) (*InfrastructureList, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	list, err := c.graphql[InfrastructureList](ctx, "listInfras", `query ($projectID: ID!, $request: ListInfraRequest) {
		listInfras(projectID: $projectID, request: $request) {
			totalNoOfInfras
			infras `+infrastructureFields+`
		}
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return nil, fmt.Errorf("list infrastructures of project %s: %w", projectID, err)
	}
	return &list, nil
}

// GetInfrastructureManifest returns the YAML that installs the agent, or upgrades
// it to the version of the control plane. It holds credentials of the agent.
func (c *Client) GetInfrastructureManifest(ctx context.Context, projectID, infrastructureID string) (string, error) {
	if err := require("project ID", projectID, "infrastructure ID", infrastructureID); err != nil {
		return "", err
	}
	manifest, err := c.graphql[string](ctx, "getInfraManifest", `query ($projectID: ID!, $infraID: ID!) {
		getInfraManifest(projectID: $projectID, infraID: $infraID, upgrade: true)
	}`, map[string]any{"projectID": projectID, "infraID": infrastructureID})
	if err != nil {
		return "", fmt.Errorf("get manifest of infrastructure %s: %w", infrastructureID, err)
	}
	return manifest, nil
}

// DeleteInfrastructure disconnects an infrastructure. Delete what its manifest
// created to remove the agent from the cluster.
func (c *Client) DeleteInfrastructure(ctx context.Context, projectID, infrastructureID string) error {
	if err := require("project ID", projectID, "infrastructure ID", infrastructureID); err != nil {
		return err
	}
	_, err := c.graphql[string](ctx, "deleteInfra", `mutation ($projectID: ID!, $infraID: String!) {
		deleteInfra(projectID: $projectID, infraID: $infraID)
	}`, map[string]any{"projectID": projectID, "infraID": infrastructureID})
	if err != nil {
		return fmt.Errorf("delete infrastructure %s of project %s: %w", infrastructureID, projectID, err)
	}
	return nil
}

// ServerVersion returns the version of the control plane.
func (c *Client) ServerVersion(ctx context.Context) (string, error) {
	version, err := c.graphql[struct {
		Value string `json:"value"`
	}](ctx, "getServerVersion", `query { getServerVersion { value } }`, nil)
	if err != nil {
		return "", fmt.Errorf("get server version: %w", err)
	}
	return version.Value, nil
}

// AgentVersions tells which versions of the agent work with the server.
type AgentVersions struct {
	Latest     string   `json:"latestVersion"`
	Compatible []string `json:"compatibleVersions"`
}

// GetAgentVersions returns the versions of the agent that work with the server.
func (c *Client) GetAgentVersions(ctx context.Context, projectID string) (*AgentVersions, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	versions, err := c.graphql[AgentVersions](ctx, "getVersionDetails", `query ($projectID: ID!) {
		getVersionDetails(projectID: $projectID) { latestVersion compatibleVersions }
	}`, map[string]any{"projectID": projectID})
	if err != nil {
		return nil, fmt.Errorf("get agent versions: %w", err)
	}
	return &versions, nil
}
