package litmus

import (
	"context"
	"fmt"
)

// GitAuthType is how Litmus logs in to a git repository.
type GitAuthType string

// Ways to log in to a git repository.
const (
	GitAuthTypeNone  GitAuthType = "NONE"
	GitAuthTypeBasic GitAuthType = "BASIC"
	GitAuthTypeToken GitAuthType = "TOKEN"
	GitAuthTypeSSH   GitAuthType = "SSH"
)

// GitAuth holds the credentials for a git repository. The zero value is for public ones.
type GitAuth struct {
	Type GitAuthType `json:"authType"`
	// Token is for GitAuthTypeToken.
	Token string `json:"token,omitzero"`
	// Username and Password are for GitAuthTypeBasic.
	Username string `json:"userName,omitzero"`
	Password string `json:"password,omitzero"`
	// SSHPrivateKey is for GitAuthTypeSSH. [Client.GenerateSSHKey] creates one.
	SSHPrivateKey string `json:"sshPrivateKey,omitzero"`
}

// complete sets the default type and checks that its credentials are there, because
// Litmus crashes on the request when they are not.
func (a *GitAuth) complete() error {
	switch a.Type {
	case "":
		a.Type = GitAuthTypeNone
	case GitAuthTypeBasic:
		return require("git username", a.Username, "git password", a.Password)
	case GitAuthTypeToken:
		return require("git token", a.Token)
	case GitAuthTypeSSH:
		return require("SSH private key", a.SSHPrivateKey)
	}
	return nil
}

// SSHKey is a key pair to access a git repository.
type SSHKey struct {
	Public  string `json:"publicKey"`
	Private string `json:"privateKey"`
}

// Hub is a collection of faults and experiments that a project can use.
type Hub struct {
	Audit
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	URL         string   `json:"repoURL"`
	Branch      string   `json:"repoBranch"`
	// AuthType is empty for the default hub.
	AuthType GitAuthType `json:"authType"`
	// IsDefault marks the hub that comes with Litmus, which cannot be changed.
	IsDefault bool `json:"isDefault"`
	// IsAvailable tells if Litmus has a clone of the repository. It is always false for
	// remote hubs, even when they work.
	IsAvailable bool `json:"isAvailable"`
	Faults      int  `json:"totalFaults,string"`
	Experiments int  `json:"totalExperiments,string"`
	SyncedAt    Time `json:"lastSyncedAt"`
}

// HubSpec describes a hub kept in a git repository. Name, URL and Branch are
// mandatory. Branch can also be a tag, but Litmus cannot sync those.
type HubSpec struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags,omitzero"`
	URL         string   `json:"repoURL"`
	Branch      string   `json:"repoBranch"`
	GitAuth
}

// RemoteHubSpec describes a hub downloaded as a zip file. Name and URL are mandatory.
// The file needs a top folder with the same name as the hub.
type RemoteHubSpec struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags,omitzero"`
	URL         string   `json:"repoURL"`
}

// HubFilter keeps the hubs that match every field that is set. The default hub is
// always listed.
type HubFilter struct {
	// Name and Description are case-insensitive regular expressions.
	Name        string   `json:"chaosHubName,omitzero"`
	Description string   `json:"description,omitzero"`
	Tags        []string `json:"tags,omitzero"`
}

// ListHubsRequest filters hubs. The zero value returns them all.
type ListHubsRequest struct {
	IDs    []string   `json:"chaosHubIDs,omitzero"`
	Filter *HubFilter `json:"filter,omitzero"`
}

// FaultCategory groups the faults of a hub, such as "kubernetes" or "aws".
type FaultCategory struct {
	Name        string         `json:"name"`
	DisplayName string         `json:"displayName"`
	Description string         `json:"description"`
	Faults      []FaultSummary `json:"faults"`
}

// FaultSummary names a fault of a hub.
type FaultSummary struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
}

// Fault holds the YAML documents that define a fault.
type Fault struct {
	// Manifest is the ChaosExperiment, with the tunables and permissions.
	Manifest string `json:"fault"`
	// Engine is a ChaosEngine that runs it.
	Engine string `json:"engine"`
	// Description is the ChartServiceVersion.
	Description string `json:"csv"`
}

// PredefinedExperiment is an experiment ready to use from a hub.
type PredefinedExperiment struct {
	Name string `json:"experimentName"`
	// Manifest is YAML; [Client.CreateExperiment] needs it as JSON.
	Manifest string `json:"experimentManifest"`
	// Description is the ChartServiceVersion, in YAML.
	Description string `json:"experimentCSV"`
}

// hubInput is what the server wants to save a hub.
type hubInput struct {
	ID string `json:"id,omitzero"`
	HubSpec
	IsPrivate bool `json:"isPrivate"`
	// RemoteHub is mandatory but has no use.
	RemoteHub string `json:"remoteHub"`
}

// CreateHub adds the hub of a git repository and returns its ID.
//
// Litmus reports success even if it cannot clone the repository. Check
// [Hub.IsAvailable] with [Client.GetHub] afterwards.
func (c *Client) CreateHub(ctx context.Context, projectID string, spec HubSpec) (string, error) {
	if err := require("project ID", projectID, "hub name", spec.Name, "hub URL", spec.URL, "hub branch", spec.Branch); err != nil {
		return "", err
	}
	if err := spec.complete(); err != nil {
		return "", err
	}
	hub, err := c.graphql[Hub](ctx, "addChaosHub", `mutation ($projectID: ID!, $request: CreateChaosHubRequest!) {
		addChaosHub(projectID: $projectID, request: $request) { id }
	}`, map[string]any{"projectID": projectID, "request": hubInput{HubSpec: spec, IsPrivate: spec.Type != GitAuthTypeNone}})
	if err != nil {
		return "", fmt.Errorf("create hub %q in project %s: %w", spec.Name, projectID, err)
	}
	return hub.ID, nil
}

// CreateRemoteHub adds a hub from a zip file and returns its ID.
//
// If the download fails, Litmus returns an error but keeps the hub. Fix it with
// [Client.UpdateHub] or delete it before trying again with the same name.
func (c *Client) CreateRemoteHub(ctx context.Context, projectID string, spec RemoteHubSpec) (string, error) {
	if err := require("project ID", projectID, "hub name", spec.Name, "hub URL", spec.URL); err != nil {
		return "", err
	}
	hub, err := c.graphql[Hub](ctx, "addRemoteChaosHub", `mutation ($projectID: ID!, $request: CreateRemoteChaosHub!) {
		addRemoteChaosHub(projectID: $projectID, request: $request) { id }
	}`, map[string]any{"projectID": projectID, "request": struct {
		RemoteHubSpec
		RemoteHub string `json:"remoteHub"`
	}{RemoteHubSpec: spec}})
	if err != nil {
		return "", fmt.Errorf("create remote hub %q in project %s: %w", spec.Name, projectID, err)
	}
	return hub.ID, nil
}

// GetHub returns a hub by ID.
func (c *Client) GetHub(ctx context.Context, projectID, hubID string) (*Hub, error) {
	if err := require("project ID", projectID, "hub ID", hubID); err != nil {
		return nil, err
	}
	// The server has a query for a single one, but it does not find the default hub.
	hubs, err := c.ListHubs(ctx, projectID, ListHubsRequest{IDs: []string{hubID}})
	if err != nil {
		return nil, err
	}
	for _, hub := range hubs {
		if hub.ID == hubID {
			return &hub, nil
		}
	}
	return nil, fmt.Errorf("get hub %s of project %s: %w", hubID, projectID, ErrNotFound)
}

// ListHubs lists the hubs of a project, the default one first.
func (c *Client) ListHubs(ctx context.Context, projectID string, request ListHubsRequest) ([]Hub, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	hubs, err := c.graphql[[]Hub](ctx, "listChaosHub", `query ($projectID: ID!, $request: ListChaosHubRequest) {
		listChaosHub(projectID: $projectID, request: $request) {
			id name description tags repoURL repoBranch authType isDefault isAvailable
			totalFaults totalExperiments lastSyncedAt isRemoved
			createdAt createdBy { userID username email }
			updatedAt updatedBy { userID username email }
		}
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return nil, fmt.Errorf("list hubs of project %s: %w", projectID, err)
	}
	return hubs, nil
}

// UpdateHub replaces everything about a hub, so fields left empty are cleared,
// credentials included. Branch and credentials are not used by remote hubs.
func (c *Client) UpdateHub(ctx context.Context, projectID, hubID string, spec HubSpec) error {
	if err := require("project ID", projectID, "hub ID", hubID, "hub name", spec.Name, "hub URL", spec.URL); err != nil {
		return err
	}
	if err := spec.complete(); err != nil {
		return err
	}
	_, err := c.graphql[Hub](ctx, "updateChaosHub", `mutation ($projectID: ID!, $request: UpdateChaosHubRequest!) {
		updateChaosHub(projectID: $projectID, request: $request) { id }
	}`, map[string]any{"projectID": projectID, "request": hubInput{ID: hubID, HubSpec: spec, IsPrivate: spec.Type != GitAuthTypeNone}})
	if err != nil {
		return fmt.Errorf("update hub %s of project %s: %w", hubID, projectID, err)
	}
	return nil
}

// SyncHub fetches the current content of a hub. Litmus syncs the default one by itself.
func (c *Client) SyncHub(ctx context.Context, projectID, hubID string) error {
	if err := require("project ID", projectID, "hub ID", hubID); err != nil {
		return err
	}
	_, err := c.graphql[string](ctx, "syncChaosHub", `mutation ($projectID: ID!, $hubID: ID!) {
		syncChaosHub(projectID: $projectID, id: $hubID)
	}`, map[string]any{"projectID": projectID, "hubID": hubID})
	if err != nil {
		return fmt.Errorf("sync hub %s of project %s: %w", hubID, projectID, err)
	}
	return nil
}

// DeleteHub deletes a hub.
func (c *Client) DeleteHub(ctx context.Context, projectID, hubID string) error {
	if err := require("project ID", projectID, "hub ID", hubID); err != nil {
		return err
	}
	_, err := c.graphql[bool](ctx, "deleteChaosHub", `mutation ($projectID: ID!, $hubID: ID!) {
		deleteChaosHub(projectID: $projectID, hubID: $hubID)
	}`, map[string]any{"projectID": projectID, "hubID": hubID})
	if err != nil {
		return fmt.Errorf("delete hub %s of project %s: %w", hubID, projectID, err)
	}
	return nil
}

// ListFaults lists the faults of a hub by category.
func (c *Client) ListFaults(ctx context.Context, projectID, hubID string) ([]FaultCategory, error) {
	if err := require("project ID", projectID, "hub ID", hubID); err != nil {
		return nil, err
	}
	type chart struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec struct {
			DisplayName string         `json:"displayName"`
			Description string         `json:"categoryDescription"`
			Faults      []FaultSummary `json:"faults"`
		} `json:"spec"`
	}
	charts, err := c.graphql[[]chart](ctx, "listChaosFaults", `query ($projectID: ID!, $hubID: ID!) {
		listChaosFaults(projectID: $projectID, hubID: $hubID) {
			metadata { name }
			spec { displayName categoryDescription faults { name displayName description } }
		}
	}`, map[string]any{"projectID": projectID, "hubID": hubID})
	if err != nil {
		return nil, fmt.Errorf("list faults of hub %s: %w", hubID, err)
	}
	categories := make([]FaultCategory, len(charts))
	for i, chart := range charts {
		categories[i] = FaultCategory{
			Name: chart.Metadata.Name, DisplayName: chart.Spec.DisplayName, Description: chart.Spec.Description, Faults: chart.Spec.Faults,
		}
	}
	return categories, nil
}

// GetFault returns a fault of a hub by the names of its category and its own.
func (c *Client) GetFault(ctx context.Context, projectID, hubID, category, name string) (*Fault, error) {
	if err := require("project ID", projectID, "hub ID", hubID, "fault category", category, "fault name", name); err != nil {
		return nil, err
	}
	fault, err := c.graphql[Fault](ctx, "getChaosFault", `query ($projectID: ID!, $request: ExperimentRequest!) {
		getChaosFault(projectID: $projectID, request: $request) { fault engine csv }
	}`, map[string]any{"projectID": projectID, "request": map[string]string{
		"hubID": hubID, "category": category, "experimentName": name,
	}})
	// Litmus answers with empty documents when there is no such fault.
	if err == nil && fault == (Fault{}) {
		err = ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get fault %s/%s of hub %s: %w", category, name, hubID, err)
	}
	return &fault, nil
}

const predefinedExperimentFields = `{ experimentName experimentManifest experimentCSV }`

// ListPredefinedExperiments lists the experiments of a hub.
func (c *Client) ListPredefinedExperiments(ctx context.Context, projectID, hubID string) ([]PredefinedExperiment, error) {
	if err := require("project ID", projectID, "hub ID", hubID); err != nil {
		return nil, err
	}
	experiments, err := c.graphql[[]PredefinedExperiment](ctx, "listPredefinedExperiments", `query ($projectID: ID!, $hubID: ID!) {
		listPredefinedExperiments(projectID: $projectID, hubID: $hubID) `+predefinedExperimentFields+`
	}`, map[string]any{"projectID": projectID, "hubID": hubID})
	if err != nil {
		return nil, fmt.Errorf("list predefined experiments of hub %s: %w", hubID, err)
	}
	return experiments, nil
}

// GetPredefinedExperiment returns an experiment of a hub by name.
func (c *Client) GetPredefinedExperiment(ctx context.Context, projectID, hubID, name string) (*PredefinedExperiment, error) {
	if err := require("project ID", projectID, "hub ID", hubID, "experiment name", name); err != nil {
		return nil, err
	}
	experiments, err := c.graphql[[]PredefinedExperiment](ctx, "getPredefinedExperiment", `query ($projectID: ID!, $hubID: ID!, $names: [String!]!) {
		getPredefinedExperiment(projectID: $projectID, hubID: $hubID, experimentName: $names) `+predefinedExperimentFields+`
	}`, map[string]any{"projectID": projectID, "hubID": hubID, "names": []string{name}})
	if err == nil && len(experiments) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get predefined experiment %q of hub %s: %w", name, hubID, err)
	}
	return &experiments[0], nil
}

// GenerateSSHKey creates a key pair. Litmus does not keep it: add the public key to the
// git server and send the private one in [GitAuth].
func (c *Client) GenerateSSHKey(ctx context.Context) (*SSHKey, error) {
	key, err := c.graphql[SSHKey](ctx, "generateSSHKey", `mutation { generateSSHKey { publicKey privateKey } }`, nil)
	if err != nil {
		return nil, fmt.Errorf("generate SSH key: %w", err)
	}
	return &key, nil
}
