package litmus

import (
	"context"
	"fmt"
)

// RunPhase is the state of an experiment run.
type RunPhase string

// Phases of an experiment run.
const (
	RunPhaseQueued             RunPhase = "Queued"
	RunPhaseRunning            RunPhase = "Running"
	RunPhaseCompleted          RunPhase = "Completed"
	RunPhaseCompletedWithError RunPhase = "Completed_With_Error"
	RunPhaseStopped            RunPhase = "Stopped"
	RunPhaseSkipped            RunPhase = "Skipped"
	RunPhaseError              RunPhase = "Error"
	RunPhaseTimeout            RunPhase = "Timeout"
	RunPhaseTerminated         RunPhase = "Terminated"
	RunPhaseNotAvailable       RunPhase = "NA"
)

// ExperimentRunSummary is what an experiment tells about each of its recent runs.
type ExperimentRunSummary struct {
	Audit
	// ID is empty until the agent starts the run.
	ID    string   `json:"experimentRunID"`
	Phase RunPhase `json:"phase"`
	// ResiliencyScore goes from 0 to 100. It is 0 until the run completes.
	ResiliencyScore float64 `json:"resiliencyScore"`
	// Sequence numbers the runs of an experiment from 1.
	Sequence int `json:"runSequence"`
}

// ExperimentRun is one execution of an experiment.
type ExperimentRun struct {
	ExperimentRunSummary
	ProjectID      string            `json:"projectID"`
	ExperimentID   string            `json:"experimentID"`
	ExperimentName string            `json:"experimentName"`
	NotifyID       string            `json:"notifyID"`
	Infrastructure InfrastructureRef `json:"infra"`
	Weights        []FaultWeight     `json:"weightages"`
	Manifest       string            `json:"experimentManifest"`
	// ExecutionData is a JSON document with the state of each step.
	ExecutionData string `json:"executionData"`
	TotalFaults   int    `json:"totalFaults"`
	FaultsPassed  int    `json:"faultsPassed"`
	FaultsFailed  int    `json:"faultsFailed"`
	FaultsAwaited int    `json:"faultsAwaited"`
	FaultsStopped int    `json:"faultsStopped"`
	FaultsNA      int    `json:"faultsNa"`
}

const experimentRunFields = `{
	projectID experimentID experimentName experimentRunID notifyID phase resiliencyScore runSequence
	experimentManifest executionData totalFaults faultsPassed faultsFailed faultsAwaited faultsStopped faultsNa isRemoved
	weightages { faultName weightage }
	infra { infraID name environmentID isActive }
	createdAt createdBy { userID username email }
	updatedAt updatedBy { userID username email }
}`

// GetExperimentRun returns a run by ID.
func (c *Client) GetExperimentRun(ctx context.Context, projectID, runID string) (*ExperimentRun, error) {
	if err := require("project ID", projectID, "run ID", runID); err != nil {
		return nil, err
	}
	run, err := c.graphql[ExperimentRun](ctx, "getExperimentRun", `query ($projectID: ID!, $runID: ID) {
		getExperimentRun(projectID: $projectID, experimentRunID: $runID) `+experimentRunFields+`
	}`, map[string]any{"projectID": projectID, "runID": runID})
	if err != nil {
		return nil, fmt.Errorf("get experiment run %s of project %s: %w", runID, projectID, err)
	}
	return &run, nil
}

// FindExperimentRunByNotifyID returns the run that [Client.RunExperiment] started. It
// works right away, while the ID of the run is only known once the agent starts it.
func (c *Client) FindExperimentRunByNotifyID(ctx context.Context, projectID, notifyID string) (*ExperimentRun, error) {
	if err := require("project ID", projectID, "notify ID", notifyID); err != nil {
		return nil, err
	}
	run, err := c.graphql[ExperimentRun](ctx, "getExperimentRun", `query ($projectID: ID!, $notifyID: ID) {
		getExperimentRun(projectID: $projectID, notifyID: $notifyID) `+experimentRunFields+`
	}`, map[string]any{"projectID": projectID, "notifyID": notifyID})
	if err != nil {
		return nil, fmt.Errorf("find experiment run by notify ID %s in project %s: %w", notifyID, projectID, err)
	}
	return &run, nil
}

// ExperimentRunFilter keeps the runs that match every field that is set.
type ExperimentRunFilter struct {
	// ExperimentName is a case-sensitive regular expression.
	ExperimentName   string     `json:"experimentName,omitzero"`
	InfrastructureID string     `json:"infraID,omitzero"`
	Phases           []RunPhase `json:"experimentRunStatus,omitzero"`
}

// ListExperimentRunsRequest filters and pages runs. The zero value returns all of
// them.
type ListExperimentRunsRequest struct {
	IDs           []string             `json:"experimentRunIDs,omitzero"`
	ExperimentIDs []string             `json:"experimentIDs,omitzero"`
	Pagination    *Pagination          `json:"pagination,omitzero"`
	Filter        *ExperimentRunFilter `json:"filter,omitzero"`
}

// ExperimentRunList is a page of runs. Total counts every match, not just the page.
type ExperimentRunList struct {
	Runs  []ExperimentRun `json:"experimentRuns"`
	Total int             `json:"totalNoOfExperimentRuns"`
}

// ListExperimentRuns lists the runs of the experiments of a project, the last
// updated first.
func (c *Client) ListExperimentRuns(ctx context.Context, projectID string, request ListExperimentRunsRequest) (*ExperimentRunList, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	list, err := c.graphql[ExperimentRunList](ctx, "listExperimentRun", `query ($projectID: ID!, $request: ListExperimentRunRequest!) {
		listExperimentRun(projectID: $projectID, request: $request) {
			totalNoOfExperimentRuns
			experimentRuns `+experimentRunFields+`
		}
	}`, map[string]any{"projectID": projectID, "request": request})
	if err != nil {
		return nil, fmt.Errorf("list experiment runs of project %s: %w", projectID, err)
	}
	return &list, nil
}

// StopExperimentRun stops one run. Its phase changes at once, but its pods can take
// some seconds to end. Litmus reports success if the run does not exist.
func (c *Client) StopExperimentRun(ctx context.Context, projectID, experimentID, runID string) error {
	// Without a run ID the server would stop them all. It also takes a notify ID, but
	// then it marks the run as stopped without telling the agent.
	if err := require("project ID", projectID, "experiment ID", experimentID, "run ID", runID); err != nil {
		return err
	}
	_, err := c.graphql[bool](ctx, "stopExperimentRuns", `mutation ($projectID: ID!, $experimentID: String!, $runID: String) {
		stopExperimentRuns(projectID: $projectID, experimentID: $experimentID, experimentRunID: $runID)
	}`, map[string]any{"projectID": projectID, "experimentID": experimentID, "runID": runID})
	if err != nil {
		return fmt.Errorf("stop run %s of experiment %s: %w", runID, experimentID, err)
	}
	return nil
}

// StopExperimentRuns stops all the runs of an experiment that are in progress. It
// fails if there are none, unless the experiment has a schedule.
func (c *Client) StopExperimentRuns(ctx context.Context, projectID, experimentID string) error {
	if err := require("project ID", projectID, "experiment ID", experimentID); err != nil {
		return err
	}
	_, err := c.graphql[bool](ctx, "stopExperimentRuns", `mutation ($projectID: ID!, $experimentID: String!) {
		stopExperimentRuns(projectID: $projectID, experimentID: $experimentID)
	}`, map[string]any{"projectID": projectID, "experimentID": experimentID})
	if err != nil {
		return fmt.Errorf("stop runs of experiment %s of project %s: %w", experimentID, projectID, err)
	}
	return nil
}

// DeleteExperimentRun deletes one run of an experiment.
func (c *Client) DeleteExperimentRun(ctx context.Context, projectID, experimentID, runID string) error {
	// Without a run ID the server would delete the experiment.
	if err := require("project ID", projectID, "experiment ID", experimentID, "run ID", runID); err != nil {
		return err
	}
	_, err := c.graphql[bool](ctx, "deleteChaosExperiment", `mutation ($projectID: ID!, $experimentID: String!, $runID: String) {
		deleteChaosExperiment(projectID: $projectID, experimentID: $experimentID, experimentRunID: $runID)
	}`, map[string]any{"projectID": projectID, "experimentID": experimentID, "runID": runID})
	if err != nil {
		return fmt.Errorf("delete run %s of experiment %s: %w", runID, experimentID, err)
	}
	return nil
}
