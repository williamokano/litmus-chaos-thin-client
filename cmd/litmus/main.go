// Command litmus runs single operations of the client, mostly to try it out.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"iter"
	"os"
	"os/signal"
	"slices"
	"strings"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
	"github.com/williamokano/litmus-chaos-thin-client/cmd/litmus/internal/handlers"
)

var commands = map[string]handlers.Handler{
	"list-projects":  handlers.ListProjects,
	"get-project":    handlers.GetProject,
	"create-project": handlers.CreateProject,
	"rename-project": handlers.RenameProject,
	"delete-project": handlers.DeleteProject,

	"list-members":         handlers.ListMembers,
	"invite-member":        handlers.InviteMember,
	"update-member-role":   handlers.UpdateMemberRole,
	"remove-member":        handlers.RemoveMember,
	"list-invitations":     handlers.ListInvitations,
	"accept-invitation":    handlers.AcceptInvitation,
	"decline-invitation":   handlers.DeclineInvitation,
	"get-project-role":     handlers.GetProjectRole,
	"leave-project":        handlers.LeaveProject,
	"list-invitable-users": handlers.ListInvitableUsers,

	"list-users":      handlers.ListUsers,
	"find-user":       handlers.FindUser,
	"get-user":        handlers.GetUser,
	"create-user":     handlers.CreateUser,
	"deactivate-user": handlers.DeactivateUser,
	"reactivate-user": handlers.ReactivateUser,
	"reset-password":  handlers.ResetPassword,
	"update-password": handlers.UpdatePassword,
	"update-profile":  handlers.UpdateProfile,

	"list-hubs":                   handlers.ListHubs,
	"get-hub":                     handlers.GetHub,
	"create-hub":                  handlers.CreateHub,
	"create-remote-hub":           handlers.CreateRemoteHub,
	"update-hub":                  handlers.UpdateHub,
	"sync-hub":                    handlers.SyncHub,
	"delete-hub":                  handlers.DeleteHub,
	"list-faults":                 handlers.ListFaults,
	"get-fault":                   handlers.GetFault,
	"list-predefined-experiments": handlers.ListPredefinedExperiments,
	"get-predefined-experiment":   handlers.GetPredefinedExperiment,
	"generate-ssh-key":            handlers.GenerateSSHKey,

	"get-gitops":     handlers.GetGitOps,
	"enable-gitops":  handlers.EnableGitOps,
	"update-gitops":  handlers.UpdateGitOps,
	"disable-gitops": handlers.DisableGitOps,

	"get-image-registry":    handlers.GetImageRegistry,
	"update-image-registry": handlers.UpdateImageRegistry,

	"create-token": handlers.CreateToken,
	"list-tokens":  handlers.ListTokens,
	"delete-token": handlers.DeleteToken,
	"logout":       handlers.Logout,

	"get-experiment-stats":     handlers.GetExperimentStats,
	"get-experiment-run-stats": handlers.GetExperimentRunStats,
	"get-infrastructure-stats": handlers.GetInfrastructureStats,

	"get-probe-history":  handlers.GetProbeHistory,
	"list-probe-results": handlers.ListProbeResults,

	"watch-infrastructures":   handlers.WatchInfrastructures,
	"get-pod-logs":            handlers.GetPodLogs,
	"list-namespaces":         handlers.ListNamespaces,
	"list-kubernetes-objects": handlers.ListKubernetesObjects,

	"list-environments":  handlers.ListEnvironments,
	"get-environment":    handlers.GetEnvironment,
	"create-environment": handlers.CreateEnvironment,
	"update-environment": handlers.UpdateEnvironment,
	"delete-environment": handlers.DeleteEnvironment,

	"list-infrastructures":        handlers.ListInfrastructures,
	"get-infrastructure":          handlers.GetInfrastructure,
	"register-infrastructure":     handlers.RegisterInfrastructure,
	"get-infrastructure-manifest": handlers.GetInfrastructureManifest,
	"delete-infrastructure":       handlers.DeleteInfrastructure,
	"get-agent-versions":          handlers.GetAgentVersions,

	"list-probes":        handlers.ListProbes,
	"get-probe":          handlers.GetProbe,
	"get-probe-manifest": handlers.GetProbeManifest,
	"create-probe":       handlers.CreateProbe,
	"update-probe":       handlers.UpdateProbe,
	"delete-probe":       handlers.DeleteProbe,

	"list-experiments":  handlers.ListExperiments,
	"get-experiment":    handlers.GetExperiment,
	"create-experiment": handlers.CreateExperiment,
	"update-experiment": handlers.UpdateExperiment,
	"run-experiment":    handlers.RunExperiment,
	"pause-experiment":  handlers.PauseExperiment,
	"resume-experiment": handlers.ResumeExperiment,
	"delete-experiment": handlers.DeleteExperiment,

	"list-experiment-runs":  handlers.ListExperimentRuns,
	"get-experiment-run":    handlers.GetExperimentRun,
	"stop-experiment-run":   handlers.StopExperimentRun,
	"stop-experiment-runs":  handlers.StopExperimentRuns,
	"delete-experiment-run": handlers.DeleteExperimentRun,

	"server-version": handlers.ServerVersion,
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	slices.Sort(names)
	usage := "usage: litmus <command> [flags]\n\ncommands:\n  " + strings.Join(names, "\n  ")
	if len(args) == 0 {
		return errors.New(usage)
	}
	execute, ok := commands[args[0]]
	if !ok {
		return fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}

	conn, o, err := parseFlags(args[0], args[1:])
	if err != nil {
		return err
	}
	client, err := litmus.New(ctx, cmp.Or(conn.host, os.Getenv("LITMUS_CHAOS_HOST")), litmus.Credentials{
		Token:    cmp.Or(conn.token, os.Getenv("LITMUS_CHAOS_TOKEN")),
		Username: os.Getenv("LITMUS_CHAOS_USERNAME"),
		Password: os.Getenv("LITMUS_CHAOS_PASSWORD"),
	})
	if err != nil {
		return err
	}
	result, err := execute(ctx, client, o)
	if err != nil || result == nil {
		return err
	}
	// Manifests are meant for other programs, such as kubectl.
	if text, ok := result.(string); ok {
		_, err := fmt.Fprintln(out, text)
		return err
	}
	encoder := json.NewEncoder(out)
	if events, ok := result.(iter.Seq2[litmus.InfrastructureEvent, error]); ok {
		for event, err := range events {
			if ctx.Err() != nil {
				return nil // stopped with Ctrl+C
			}
			if err != nil {
				return err
			}
			if err := encoder.Encode(event); err != nil {
				return err
			}
		}
		return nil
	}
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}
