package litmus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// InfrastructureRef identifies the infrastructure an experiment runs on.
type InfrastructureRef struct {
	ID            string `json:"infraID"`
	Name          string `json:"name"`
	EnvironmentID string `json:"environmentID"`
	IsActive      bool   `json:"isActive"`
}

// FaultWeight is how much a fault counts for the resiliency score.
type FaultWeight struct {
	Fault  string `json:"faultName"`
	Weight int    `json:"weightage"`
}

// Experiment is a set of faults that runs on demand or on a schedule.
type Experiment struct {
	Audit
	ProjectID   string   `json:"projectID"`
	ID          string   `json:"experimentID"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	// Schedule is the cron expression of a CronWorkflow, and empty otherwise.
	Schedule       string            `json:"cronSyntax"`
	Manifest       string            `json:"experimentManifest"`
	Weights        []FaultWeight     `json:"weightages"`
	Infrastructure InfrastructureRef `json:"infra"`
	// RecentRuns are the last 10 runs, the latest first.
	RecentRuns []ExperimentRunSummary `json:"recentExperimentRunDetails"`
}

const experimentFields = `{
	projectID experimentID name description tags cronSyntax experimentManifest isRemoved
	weightages { faultName weightage }
	infra { infraID name environmentID isActive }
	recentExperimentRunDetails {
		experimentRunID phase resiliencyScore runSequence
		createdAt createdBy { userID username email }
		updatedAt updatedBy { userID username email }
	}
	createdAt createdBy { userID username email }
	updatedAt updatedBy { userID username email }
}`

// ExperimentSpec is the part of an experiment that can be written.
// InfrastructureID and Manifest are mandatory.
type ExperimentSpec struct {
	InfrastructureID string
	Description      string
	Tags             []string
	// Manifest is an Argo Workflow or CronWorkflow in JSON, not YAML. Its
	// metadata.name names the experiment. The "weight" label of a template sets the
	// weight of its fault, which is 10 by default.
	Manifest string
}

func (c *Client) saveExperiment(ctx context.Context, mutation, projectID, experimentID string, spec ExperimentSpec) (string, error) {
	if err := require("project ID", projectID, "infrastructure ID", spec.InfrastructureID, "manifest", spec.Manifest); err != nil {
		return "", err
	}
	var manifest struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal([]byte(spec.Manifest), &manifest); err != nil {
		return "", fmt.Errorf("parse experiment manifest as JSON: %w", err)
	}
	if err := require("metadata.name of the manifest", manifest.Metadata.Name); err != nil {
		return "", err
	}
	response, err := c.graphql[struct {
		ID string `json:"experimentID"`
	}](ctx, mutation, `mutation ($projectID: ID!, $request: ChaosExperimentRequest!) {
		`+mutation+`(projectID: $projectID, request: $request) { experimentID }
	}`, map[string]any{"projectID": projectID, "request": struct {
		ID               string        `json:"experimentID,omitzero"`
		InfrastructureID string        `json:"infraID"`
		Name             string        `json:"experimentName"`
		Description      string        `json:"experimentDescription"`
		Tags             []string      `json:"tags,omitzero"`
		Manifest         string        `json:"experimentManifest"`
		Schedule         string        `json:"cronSyntax"` // the server reads it from the manifest
		Weights          []FaultWeight `json:"weightages"` // and these too
		IsCustom         bool          `json:"isCustomExperiment"`
	}{
		experimentID, spec.InfrastructureID, manifest.Metadata.Name, spec.Description, spec.Tags,
		spec.Manifest, "", []FaultWeight{}, true,
	}})
	return response.ID, err
}

// CreateExperiment saves an experiment without running it, and returns its ID. The
// infrastructure has to be active.
func (c *Client) CreateExperiment(ctx context.Context, projectID string, spec ExperimentSpec) (string, error) {
	id, err := c.saveExperiment(ctx, "createChaosExperiment", projectID, "", spec)
	if err != nil {
		return "", fmt.Errorf("create experiment in project %s: %w", projectID, err)
	}
	return id, nil
}

// UpdateExperiment replaces an experiment, including the fields that are not set.
// The infrastructure has to be active. Litmus reports success if the experiment does
// not exist.
func (c *Client) UpdateExperiment(ctx context.Context, projectID, experimentID string, spec ExperimentSpec) error {
	if err := require("experiment ID", experimentID); err != nil {
		return err
	}
	if _, err := c.saveExperiment(ctx, "updateChaosExperiment", projectID, experimentID, spec); err != nil {
		return fmt.Errorf("update experiment %s of project %s: %w", experimentID, projectID, err)
	}
	return nil
}

// GetExperiment returns an experiment by ID.
func (c *Client) GetExperiment(ctx context.Context, projectID, experimentID string) (*Experiment, error) {
	if err := require("project ID", projectID, "experiment ID", experimentID); err != nil {
		return nil, err
	}
	response, err := c.graphql[struct {
		Experiment Experiment `json:"experimentDetails"`
	}](ctx, "getExperiment", `query ($projectID: ID!, $experimentID: String!) {
		getExperiment(projectID: $projectID, experimentID: $experimentID) { experimentDetails `+experimentFields+` }
	}`, map[string]any{"projectID": projectID, "experimentID": experimentID})
	if err != nil {
		return nil, fmt.Errorf("get experiment %s of project %s: %w", experimentID, projectID, err)
	}
	return &response.Experiment, nil
}

// ScheduleType tells experiments with a schedule from the others.
type ScheduleType string

// Values to filter experiments by.
const (
	ScheduleTypeCron    ScheduleType = "CRON"
	ScheduleTypeNonCron ScheduleType = "NON_CRON"
)

// ExperimentFilter keeps the experiments that match every field that is set.
type ExperimentFilter struct {
	// Name is a case-sensitive regular expression.
	Name                 string       `json:"experimentName,omitzero"`
	InfrastructureID     string       `json:"infraID,omitzero"`
	InfrastructureActive *bool        `json:"infraActive,omitzero"`
	ScheduleType         ScheduleType `json:"scheduleType,omitzero"`
}

// ListExperimentsRequest filters and pages experiments. The zero value returns all
// of them.
type ListExperimentsRequest struct {
	IDs        []string          `json:"experimentIDs,omitzero"`
	Pagination *Pagination       `json:"pagination,omitzero"`
	Filter     *ExperimentFilter `json:"filter,omitzero"`
}

// ExperimentList is a page of experiments. Total counts every match, not just the
// page.
type ExperimentList struct {
	Experiments []Experiment `json:"experiments"`
	Total       int          `json:"totalNoOfExperiments"`
}

// ListExperiments lists the experiments of a project, the last updated first.
func (c *Client) ListExperiments(ctx context.Context, projectID string, request ListExperimentsRequest) (*ExperimentList, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	list, err := c.graphql[ExperimentList](ctx, "listExperiment", `query ($projectID: ID!, $request: ListExperimentRequest!) {
		listExperiment(projectID: $projectID, request: $request) {
			totalNoOfExperiments
			experiments `+experimentFields+`
		}
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return nil, fmt.Errorf("list experiments of project %s: %w", projectID, err)
	}
	return &list, nil
}

// RunExperiment starts an experiment. It returns a notify ID, to follow the run with
// [Client.FindExperimentRunByNotifyID]. The ID is empty for scheduled experiments,
// whose schedule starts instead.
func (c *Client) RunExperiment(ctx context.Context, projectID, experimentID string) (string, error) {
	if err := require("project ID", projectID, "experiment ID", experimentID); err != nil {
		return "", err
	}
	response, err := c.graphql[struct {
		NotifyID string `json:"notifyID"`
	}](ctx, "runChaosExperiment", `mutation ($projectID: ID!, $experimentID: String!) {
		runChaosExperiment(projectID: $projectID, experimentID: $experimentID) { notifyID }
	}`, map[string]any{"projectID": projectID, "experimentID": experimentID})
	if err != nil {
		return "", fmt.Errorf("run experiment %s of project %s: %w", experimentID, projectID, err)
	}
	return response.NotifyID, nil
}

// ErrNoSchedule is returned when pausing or resuming an experiment without a schedule.
var ErrNoSchedule = errors.New("litmus: experiment has no schedule")

// SetExperimentScheduleEnabled pauses or resumes a scheduled experiment. The
// infrastructure has to be active.
func (c *Client) SetExperimentScheduleEnabled(ctx context.Context, projectID, experimentID string, enabled bool) error {
	if err := require("project ID", projectID, "experiment ID", experimentID); err != nil {
		return err
	}
	experiment, err := c.GetExperiment(ctx, projectID, experimentID)
	if err != nil {
		return err
	}
	// The server does not check, and erases the faults of the experiment.
	if experiment.Schedule == "" {
		return fmt.Errorf("set schedule of experiment %s of project %s: %w", experimentID, projectID, ErrNoSchedule)
	}
	_, err = c.graphql[bool](ctx, "updateCronExperimentState", `mutation ($projectID: ID!, $experimentID: String!, $disable: Boolean!) {
		updateCronExperimentState(projectID: $projectID, experimentID: $experimentID, disable: $disable)
	}`, map[string]any{"projectID": projectID, "experimentID": experimentID, "disable": !enabled})
	if err != nil {
		return fmt.Errorf("set schedule of experiment %s of project %s: %w", experimentID, projectID, err)
	}
	return nil
}

// DeleteExperiment deletes an experiment and its runs.
func (c *Client) DeleteExperiment(ctx context.Context, projectID, experimentID string) error {
	if err := require("project ID", projectID, "experiment ID", experimentID); err != nil {
		return err
	}
	_, err := c.graphql[bool](ctx, "deleteChaosExperiment", `mutation ($projectID: ID!, $experimentID: String!) {
		deleteChaosExperiment(projectID: $projectID, experimentID: $experimentID)
	}`, map[string]any{"projectID": projectID, "experimentID": experimentID})
	if err != nil {
		return fmt.Errorf("delete experiment %s of project %s: %w", experimentID, projectID, err)
	}
	return nil
}
