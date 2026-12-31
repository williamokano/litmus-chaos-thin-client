package handlers

import (
	"context"
	"os"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func ListExperiments(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.ListExperiments(ctx, o.ProjectID, litmus.ListExperimentsRequest{Filter: &litmus.ExperimentFilter{
		Name: o.Name, InfrastructureID: o.InfrastructureID, ScheduleType: litmus.ScheduleType(o.Kind),
	}})
}

func GetExperiment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetExperiment(ctx, o.ProjectID, o.ExperimentID)
}

func CreateExperiment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	var id string
	err := saveExperiment(o, func(spec litmus.ExperimentSpec) (err error) {
		id, err = c.CreateExperiment(ctx, o.ProjectID, spec)
		return err
	})
	return id, err
}

func UpdateExperiment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, saveExperiment(o, func(spec litmus.ExperimentSpec) error {
		return c.UpdateExperiment(ctx, o.ProjectID, o.ExperimentID, spec)
	})
}

func RunExperiment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.RunExperiment(ctx, o.ProjectID, o.ExperimentID)
}

func PauseExperiment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.SetExperimentScheduleEnabled(ctx, o.ProjectID, o.ExperimentID, false)
}

func ResumeExperiment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.SetExperimentScheduleEnabled(ctx, o.ProjectID, o.ExperimentID, true)
}

func DeleteExperiment(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeleteExperiment(ctx, o.ProjectID, o.ExperimentID)
}

func saveExperiment(o Options, save func(litmus.ExperimentSpec) error) error {
	manifest, err := os.ReadFile(o.File)
	if err != nil {
		return err
	}
	return save(litmus.ExperimentSpec{
		InfrastructureID: o.InfrastructureID, Description: o.Description, Tags: o.Tags, Manifest: string(manifest),
	})
}
