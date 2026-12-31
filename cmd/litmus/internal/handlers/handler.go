// Package handlers implements the commands of the litmus command. Each one is in the file
// named after the one of the client that has the method it calls.
package handlers

import (
	"context"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

// newPassword is the variable with the password to set. It is not a flag because those
// show in the process list.
const newPassword = "LITMUS_CHAOS_NEW_PASSWORD"

// Handler runs a command. Its result is printed, unless it is nil: a string as is, the
// events of [litmus.Client.WatchInfrastructures] one per line, and the rest as indented JSON.
type Handler func(context.Context, *litmus.Client, Options) (any, error)

// Options are the values of the flags. Every command reads the ones it needs.
type Options struct {
	ProjectID, EnvironmentID, InfrastructureID string
	Username, Name, Description, Kind          string
	Scope, Namespace, ServiceAccount           string
	Mode, File                                 string
	ExperimentID, RunID, NotifyID              string
	UserID, Email, Role                        string
	HubID, Category                            string
	Repository, Secret, Fault                  string
	Pod, FaultPod, RunnerPod, FaultNamespace   string
	Group, Version, Resource                   string
	Days                                       int
	URL, Branch, Auth, SSHKeyFile              string
	Tags                                       []string
	// Set has the names of the flags that were given.
	Set map[string]bool
}

// changed returns a pointer to value if the flag was given, and nil otherwise.
func changed[T any](o Options, name string, value T) *T {
	if !o.Set[name] {
		return nil
	}
	return &value
}
