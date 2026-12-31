package litmus

import (
	"context"
	"fmt"
)

// ExperimentStats counts the experiments of a project.
type ExperimentStats struct {
	Total int `json:"totalExperiments"`
	// ByResiliencyScore groups the experiments that ran by their average score.
	ByResiliencyScore []ResiliencyScoreBucket `json:"totalExpCategorizedByResiliencyScore"`
}

// ResiliencyScoreBucket counts the experiments with a score from From up to the next
// limit. The limits are 0, 40 and 80; empty buckets are left out.
type ResiliencyScoreBucket struct {
	From  int `json:"id"`
	Count int `json:"count"`
}

// ExperimentRunStats counts the runs of a project by phase. Total includes the phases
// that have no counter.
type ExperimentRunStats struct {
	Total      int `json:"totalExperimentRuns"`
	Completed  int `json:"totalCompletedExperimentRuns"`
	Terminated int `json:"totalTerminatedExperimentRuns"`
	Running    int `json:"totalRunningExperimentRuns"`
	Stopped    int `json:"totalStoppedExperimentRuns"`
	Errored    int `json:"totalErroredExperimentRuns"`
}

// InfrastructureStats counts the infrastructures of a project.
type InfrastructureStats struct {
	Total       int `json:"totalInfrastructures"`
	Active      int `json:"totalActiveInfrastructure"`
	Inactive    int `json:"totalInactiveInfrastructures"`
	Confirmed   int `json:"totalConfirmedInfrastructure"`
	Unconfirmed int `json:"totalNonConfirmedInfrastructures"`
}

// GetExperimentStats counts the experiments of a project.
func (c *Client) GetExperimentStats(ctx context.Context, projectID string) (*ExperimentStats, error) {
	return c.stats[ExperimentStats](ctx, "getExperimentStats", projectID,
		`totalExperiments totalExpCategorizedByResiliencyScore { id count }`)
}

// GetExperimentRunStats counts the experiment runs of a project.
func (c *Client) GetExperimentRunStats(ctx context.Context, projectID string) (*ExperimentRunStats, error) {
	return c.stats[ExperimentRunStats](ctx, "getExperimentRunStats", projectID,
		`totalExperimentRuns totalCompletedExperimentRuns totalTerminatedExperimentRuns
		totalRunningExperimentRuns totalStoppedExperimentRuns totalErroredExperimentRuns`)
}

// GetInfrastructureStats counts the infrastructures of a project.
func (c *Client) GetInfrastructureStats(ctx context.Context, projectID string) (*InfrastructureStats, error) {
	return c.stats[InfrastructureStats](ctx, "getInfraStats", projectID,
		`totalInfrastructures totalActiveInfrastructure totalInactiveInfrastructures
		totalConfirmedInfrastructure totalNonConfirmedInfrastructures`)
}

func (c *Client) stats[T any](ctx context.Context, field, projectID, fields string) (*T, error) {
	if err := require("project ID", projectID); err != nil {
		return nil, err
	}
	stats, err := c.graphql[T](ctx, field, `query ($projectID: ID!) {
		`+field+`(projectID: $projectID) { `+fields+` }
	}`, map[string]any{"projectID": projectID})
	if err != nil {
		return nil, fmt.Errorf("%s of project %s: %w", field, projectID, err)
	}
	return &stats, nil
}
