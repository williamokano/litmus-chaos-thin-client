package litmus

import (
	"context"
	"fmt"
)

// ProbeVerdict is the outcome of a probe.
type ProbeVerdict string

// Outcomes of a probe.
const (
	ProbeVerdictPassed        ProbeVerdict = "Passed"
	ProbeVerdictFailed        ProbeVerdict = "Failed"
	ProbeVerdictAwaited       ProbeVerdict = "Awaited"
	ProbeVerdictNotApplicable ProbeVerdict = "NA"
)

// ProbeStatus is the outcome of a probe and its explanation, if any.
type ProbeStatus struct {
	Verdict     ProbeVerdict `json:"verdict"`
	Description string       `json:"description"`
}

// ProbeResult is what a probe found in an experiment run.
type ProbeResult struct {
	Probe  Probe       `json:"probe"`
	Mode   ProbeMode   `json:"mode"`
	Status ProbeStatus `json:"status"`
}

// ProbeHistory tells how a probe did in the experiments that use it.
type ProbeHistory struct {
	Name      string `json:"name"`
	TotalRuns int    `json:"totalRuns"`
	// Faults has one entry for each fault the probe is attached to.
	Faults []ProbeFaultHistory `json:"recentExecutions"`
}

// ProbeFaultHistory holds the last 10 executions of a probe with a fault, latest first.
type ProbeFaultHistory struct {
	Fault      string           `json:"faultName"`
	Mode       ProbeMode        `json:"mode"`
	Executions []ProbeExecution `json:"executionHistory"`
}

// ProbeExecution is one execution of a probe.
type ProbeExecution struct {
	Mode       ProbeMode       `json:"mode"`
	Status     ProbeStatus     `json:"status"`
	Experiment ProbeExperiment `json:"executedByExperiment"`
}

// ProbeExperiment names the experiment that executed a probe.
type ProbeExperiment struct {
	ID string `json:"experimentID"`
	// Name can be empty, even if the experiment has one.
	Name      string  `json:"experimentName"`
	UpdatedAt Time    `json:"updatedAt"`
	UpdatedBy UserRef `json:"updatedBy"`
}

// GetProbeHistory returns the recent executions of a probe.
func (c *Client) GetProbeHistory(ctx context.Context, projectID, name string) (*ProbeHistory, error) {
	if err := require("project ID", projectID, "probe name", name); err != nil {
		return nil, err
	}
	history, err := c.graphql[ProbeHistory](ctx, "getProbeReference", `query ($projectID: ID!, $probeName: ID!) {
		getProbeReference(projectID: $projectID, probeName: $probeName) {
			name totalRuns
			recentExecutions {
				faultName mode
				executionHistory {
					mode status { verdict description }
					executedByExperiment { experimentID experimentName updatedAt updatedBy { userID username email } }
				}
			}
		}
	}`, map[string]any{"projectID": projectID, "probeName": name})
	if err != nil {
		return nil, fmt.Errorf("get history of probe %q of project %s: %w", name, projectID, err)
	}
	return &history, nil
}

// ListProbeResults returns what the probes of a fault found in an experiment run. The
// name of the fault is the one its step has in the manifest of the experiment.
func (c *Client) ListProbeResults(ctx context.Context, projectID, runID, fault string) ([]ProbeResult, error) {
	if err := require("project ID", projectID, "experiment run ID", runID, "fault name", fault); err != nil {
		return nil, err
	}
	results, err := c.graphql[[]ProbeResult](ctx, "getProbesInExperimentRun", `query ($projectID: ID!, $runID: String!, $fault: String!) {
		getProbesInExperimentRun(projectID: $projectID, experimentRunID: $runID, faultName: $fault) {
			mode status { verdict description }
			probe `+probeFields+`
		}
	}`, map[string]any{"projectID": projectID, "runID": runID, "fault": fault})
	if err != nil {
		return nil, fmt.Errorf("list probe results of fault %q in run %s: %w", fault, runID, err)
	}
	return results, nil
}
