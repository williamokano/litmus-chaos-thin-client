package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func ListProbes(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	request := litmus.ListProbesRequest{NamePattern: o.Name}
	if o.Kind != "" {
		request.Types = []litmus.ProbeType{litmus.ProbeType(o.Kind)}
	}
	return c.ListProbes(ctx, o.ProjectID, request)
}

func GetProbe(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetProbe(ctx, o.ProjectID, o.Name)
}

func GetProbeManifest(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetProbeManifest(ctx, o.ProjectID, o.Name, litmus.ProbeMode(o.Mode))
}

func CreateProbe(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	spec, err := readProbe(o.File)
	if err != nil {
		return nil, err
	}
	return c.CreateProbe(ctx, o.ProjectID, spec)
}

func UpdateProbe(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	spec, err := readProbe(o.File)
	if err != nil {
		return nil, err
	}
	return nil, c.UpdateProbe(ctx, o.ProjectID, spec)
}

func DeleteProbe(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeleteProbe(ctx, o.ProjectID, o.Name)
}

// readProbe reads what get-probe prints, so that it can be edited and sent back.
func readProbe(file string) (litmus.ProbeSpec, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return litmus.ProbeSpec{}, err
	}
	var probe litmus.Probe
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields() // a typo would drop a setting otherwise
	if err := decoder.Decode(&probe); err != nil {
		return litmus.ProbeSpec{}, fmt.Errorf("read probe from %s: %w", file, err)
	}
	return probe.ProbeSpec, nil
}
