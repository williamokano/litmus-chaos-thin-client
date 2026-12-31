// Command litmus runs single operations of the client, mostly to try it out.
package main

import (
	"bytes"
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
)

// newPassword is the variable with the password to set. It is not a flag because those
// show in the process list.
const newPassword = "LITMUS_CHAOS_NEW_PASSWORD"

// stringList is a flag that can be repeated.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(value string) error {
	*l = append(*l, value)
	return nil
}

type options struct {
	projectID, environmentID, infrastructureID string
	username, name, description, kind          string
	scope, namespace, serviceAccount           string
	mode, file                                 string
	experimentID, runID, notifyID              string
	userID, email, role                        string
	hubID, category                            string
	repository, secret, fault                  string
	pod, faultPod, runnerPod, faultNamespace   string
	group, version, resource                   string
	days                                       int
	url, branch, auth, sshKeyFile              string
	tags                                       stringList
	set                                        map[string]bool
}

// changed returns a pointer to value if the flag was given, and nil otherwise.
func changed[T any](o options, name string, value T) *T {
	if !o.set[name] {
		return nil
	}
	return &value
}

// readProbe reads what get-probe prints, so that it can be edited and sent back.
// gitAuth reads the credentials of a git repository. The secrets are not flags for the
// same reason as newPassword.
func gitAuth(o options) (litmus.GitAuth, error) {
	auth := litmus.GitAuth{
		Type: litmus.GitAuthType(o.auth), Username: o.username,
		Token: os.Getenv("LITMUS_CHAOS_GIT_TOKEN"), Password: os.Getenv("LITMUS_CHAOS_GIT_PASSWORD"),
	}
	if o.sshKeyFile != "" {
		key, err := os.ReadFile(o.sshKeyFile)
		if err != nil {
			return auth, fmt.Errorf("read SSH key: %w", err)
		}
		auth.SSHPrivateKey = string(key)
	}
	return auth, nil
}

func hubSpec(o options) (litmus.HubSpec, error) {
	auth, err := gitAuth(o)
	return litmus.HubSpec{
		Name: o.name, Description: o.description, Tags: o.tags, URL: o.url, Branch: o.branch, GitAuth: auth,
	}, err
}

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

func saveExperiment(o options, save func(litmus.ExperimentSpec) error) error {
	manifest, err := os.ReadFile(o.file)
	if err != nil {
		return err
	}
	return save(litmus.ExperimentSpec{
		InfrastructureID: o.infrastructureID, Description: o.description, Tags: o.tags, Manifest: string(manifest),
	})
}

type command func(context.Context, *litmus.Client, options) (any, error)

var commands = map[string]command{
	"list-projects": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListProjects(ctx, litmus.ListProjectsRequest{Name: o.name})
	},
	"get-project": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetProject(ctx, o.projectID)
	},
	"create-project": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.CreateProject(ctx, litmus.CreateProjectRequest{Name: o.name, Description: o.description, Tags: o.tags})
	},
	"rename-project": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.RenameProject(ctx, o.projectID, o.name)
	},
	"delete-project": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeleteProject(ctx, o.projectID)
	},
	"list-members": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListMembers(ctx, o.projectID)
	},
	"invite-member": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.InviteMember(ctx, o.projectID, o.userID, litmus.MemberRole(o.role))
	},
	"update-member-role": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.UpdateMemberRole(ctx, o.projectID, o.userID, litmus.MemberRole(o.role))
	},
	"remove-member": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.RemoveMember(ctx, o.projectID, o.userID)
	},
	"list-invitations": func(ctx context.Context, c *litmus.Client, _ options) (any, error) {
		return c.ListInvitations(ctx)
	},
	"accept-invitation": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.AcceptInvitation(ctx, o.projectID)
	},
	"decline-invitation": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeclineInvitation(ctx, o.projectID)
	},
	"leave-project": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.LeaveProject(ctx, o.projectID)
	},
	"list-users": func(ctx context.Context, c *litmus.Client, _ options) (any, error) {
		return c.ListUsers(ctx)
	},
	"find-user": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.FindUserByUsername(ctx, o.username)
	},
	"get-user": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetUser(ctx, o.userID)
	},
	"create-user": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.CreateUser(ctx, litmus.CreateUserRequest{
			Username: o.username, Password: os.Getenv(newPassword), Role: litmus.Role(o.role), Email: o.email, Name: o.name,
		})
	},
	"deactivate-user": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeactivateUser(ctx, o.username)
	},
	"reactivate-user": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.ReactivateUser(ctx, o.username)
	},
	"reset-password": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.ResetPassword(ctx, o.username, os.Getenv(newPassword))
	},
	"update-password": func(ctx context.Context, c *litmus.Client, _ options) (any, error) {
		return nil, c.UpdatePassword(ctx, os.Getenv("LITMUS_CHAOS_PASSWORD"), os.Getenv(newPassword))
	},
	"update-profile": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.UpdateProfile(ctx, litmus.UpdateProfileRequest{Email: o.email, Name: o.name})
	},
	"list-hubs": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListHubs(ctx, o.projectID, litmus.ListHubsRequest{
			Filter: &litmus.HubFilter{Name: o.name, Description: o.description, Tags: o.tags},
		})
	},
	"get-hub": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetHub(ctx, o.projectID, o.hubID)
	},
	"create-hub": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		spec, err := hubSpec(o)
		if err != nil {
			return nil, err
		}
		return c.CreateHub(ctx, o.projectID, spec)
	},
	"create-remote-hub": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.CreateRemoteHub(ctx, o.projectID, litmus.RemoteHubSpec{
			Name: o.name, Description: o.description, Tags: o.tags, URL: o.url,
		})
	},
	"update-hub": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		spec, err := hubSpec(o)
		if err != nil {
			return nil, err
		}
		return nil, c.UpdateHub(ctx, o.projectID, o.hubID, spec)
	},
	"sync-hub": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.SyncHub(ctx, o.projectID, o.hubID)
	},
	"delete-hub": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeleteHub(ctx, o.projectID, o.hubID)
	},
	"list-faults": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListFaults(ctx, o.projectID, o.hubID)
	},
	"get-fault": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetFault(ctx, o.projectID, o.hubID, o.category, o.name)
	},
	"list-predefined-experiments": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListPredefinedExperiments(ctx, o.projectID, o.hubID)
	},
	"get-predefined-experiment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetPredefinedExperiment(ctx, o.projectID, o.hubID, o.name)
	},
	"generate-ssh-key": func(ctx context.Context, c *litmus.Client, _ options) (any, error) {
		return c.GenerateSSHKey(ctx)
	},
	"get-gitops": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetGitOps(ctx, o.projectID)
	},
	"enable-gitops": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		auth, err := gitAuth(o)
		if err != nil {
			return nil, err
		}
		return nil, c.EnableGitOps(ctx, o.projectID, litmus.GitOpsSpec{URL: o.url, Branch: o.branch, GitAuth: auth})
	},
	"update-gitops": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		auth, err := gitAuth(o)
		if err != nil {
			return nil, err
		}
		return nil, c.UpdateGitOps(ctx, o.projectID, litmus.GitOpsSpec{URL: o.url, Branch: o.branch, GitAuth: auth})
	},
	"disable-gitops": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DisableGitOps(ctx, o.projectID)
	},
	"get-image-registry": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetImageRegistry(ctx, o.projectID)
	},
	"update-image-registry": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.UpdateImageRegistry(ctx, o.projectID, litmus.ImageRegistrySpec{
			Name: o.name, Repository: o.repository, Type: litmus.ImageRegistryType(o.kind), SecretName: o.secret, SecretNamespace: o.namespace,
		})
	},
	"create-token": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.CreateAPIToken(ctx, o.name, o.days)
	},
	"list-tokens": func(ctx context.Context, c *litmus.Client, _ options) (any, error) {
		return c.ListAPITokens(ctx)
	},
	"delete-token": func(ctx context.Context, c *litmus.Client, _ options) (any, error) {
		return nil, c.DeleteAPIToken(ctx, os.Getenv("LITMUS_CHAOS_OLD_TOKEN"))
	},
	"logout": func(ctx context.Context, c *litmus.Client, _ options) (any, error) {
		return nil, c.Logout(ctx)
	},
	"list-invitable-users": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListInvitableUsers(ctx, o.projectID)
	},
	"get-experiment-stats": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetExperimentStats(ctx, o.projectID)
	},
	"get-experiment-run-stats": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetExperimentRunStats(ctx, o.projectID)
	},
	"get-infrastructure-stats": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetInfrastructureStats(ctx, o.projectID)
	},
	"get-agent-versions": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetAgentVersions(ctx, o.projectID)
	},
	"get-probe-history": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetProbeHistory(ctx, o.projectID, o.name)
	},
	"list-probe-results": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListProbeResults(ctx, o.projectID, o.runID, o.fault)
	},
	"watch-infrastructures": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.WatchInfrastructures(ctx, o.projectID), nil
	},
	"get-pod-logs": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetPodLogs(ctx, litmus.PodLogsRequest{
			InfrastructureID: o.infrastructureID, RunID: o.runID, Pod: o.pod, Namespace: o.namespace, StepType: o.kind,
			FaultPod: o.faultPod, RunnerPod: o.runnerPod, FaultNamespace: o.faultNamespace,
		})
	},
	"list-namespaces": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListNamespaces(ctx, o.infrastructureID)
	},
	"list-kubernetes-objects": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListKubernetesObjects(ctx, o.infrastructureID, o.namespace, litmus.KubernetesResource{
			Group: o.group, Version: o.version, Resource: o.resource,
		})
	},
	"list-environments": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListEnvironments(ctx, o.projectID, litmus.ListEnvironmentsRequest{Filter: &litmus.EnvironmentFilter{
			Name: o.name, Description: o.description, Type: litmus.EnvironmentType(o.kind), Tags: o.tags,
		}})
	},
	"get-environment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetEnvironment(ctx, o.projectID, o.environmentID)
	},
	"create-environment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.CreateEnvironment(ctx, o.projectID, litmus.CreateEnvironmentRequest{
			ID: o.environmentID, Name: o.name, Type: litmus.EnvironmentType(o.kind), Description: o.description, Tags: o.tags,
		})
	},
	"update-environment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.UpdateEnvironment(ctx, o.projectID, litmus.UpdateEnvironmentRequest{
			ID:          o.environmentID,
			Name:        changed(o, "name", o.name),
			Type:        changed(o, "type", litmus.EnvironmentType(o.kind)),
			Description: changed(o, "description", o.description),
			Tags:        o.tags,
		})
	},
	"delete-environment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeleteEnvironment(ctx, o.projectID, o.environmentID)
	},
	"list-infrastructures": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListInfrastructures(ctx, o.projectID, litmus.ListInfrastructuresRequest{Filter: &litmus.InfrastructureFilter{
			Name: o.name, Description: o.description, Scope: litmus.InfrastructureScope(o.scope), Tags: o.tags,
		}})
	},
	"get-infrastructure": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetInfrastructure(ctx, o.projectID, o.infrastructureID)
	},
	"register-infrastructure": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.RegisterInfrastructure(ctx, o.projectID, litmus.RegisterInfrastructureRequest{
			Name: o.name, EnvironmentID: o.environmentID, Scope: litmus.InfrastructureScope(o.scope),
			Description: o.description, Tags: o.tags, Namespace: o.namespace, ServiceAccount: o.serviceAccount,
		})
	},
	"get-infrastructure-manifest": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetInfrastructureManifest(ctx, o.projectID, o.infrastructureID)
	},
	"delete-infrastructure": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeleteInfrastructure(ctx, o.projectID, o.infrastructureID)
	},
	"list-probes": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		request := litmus.ListProbesRequest{NamePattern: o.name}
		if o.kind != "" {
			request.Types = []litmus.ProbeType{litmus.ProbeType(o.kind)}
		}
		return c.ListProbes(ctx, o.projectID, request)
	},
	"get-probe": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetProbe(ctx, o.projectID, o.name)
	},
	"get-probe-manifest": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetProbeManifest(ctx, o.projectID, o.name, litmus.ProbeMode(o.mode))
	},
	"create-probe": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		spec, err := readProbe(o.file)
		if err != nil {
			return nil, err
		}
		return c.CreateProbe(ctx, o.projectID, spec)
	},
	"update-probe": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		spec, err := readProbe(o.file)
		if err != nil {
			return nil, err
		}
		return nil, c.UpdateProbe(ctx, o.projectID, spec)
	},
	"delete-probe": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeleteProbe(ctx, o.projectID, o.name)
	},
	"list-experiments": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.ListExperiments(ctx, o.projectID, litmus.ListExperimentsRequest{Filter: &litmus.ExperimentFilter{
			Name: o.name, InfrastructureID: o.infrastructureID, ScheduleType: litmus.ScheduleType(o.kind),
		}})
	},
	"get-experiment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.GetExperiment(ctx, o.projectID, o.experimentID)
	},
	"create-experiment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		var id string
		err := saveExperiment(o, func(spec litmus.ExperimentSpec) (err error) {
			id, err = c.CreateExperiment(ctx, o.projectID, spec)
			return err
		})
		return id, err
	},
	"update-experiment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, saveExperiment(o, func(spec litmus.ExperimentSpec) error {
			return c.UpdateExperiment(ctx, o.projectID, o.experimentID, spec)
		})
	},
	"run-experiment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return c.RunExperiment(ctx, o.projectID, o.experimentID)
	},
	"pause-experiment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.SetExperimentScheduleEnabled(ctx, o.projectID, o.experimentID, false)
	},
	"resume-experiment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.SetExperimentScheduleEnabled(ctx, o.projectID, o.experimentID, true)
	},
	"delete-experiment": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeleteExperiment(ctx, o.projectID, o.experimentID)
	},
	"list-experiment-runs": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		request := litmus.ListExperimentRunsRequest{Filter: &litmus.ExperimentRunFilter{ExperimentName: o.name, InfrastructureID: o.infrastructureID}}
		if o.experimentID != "" {
			request.ExperimentIDs = []string{o.experimentID}
		}
		return c.ListExperimentRuns(ctx, o.projectID, request)
	},
	"get-experiment-run": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		if o.notifyID != "" {
			return c.FindExperimentRunByNotifyID(ctx, o.projectID, o.notifyID)
		}
		return c.GetExperimentRun(ctx, o.projectID, o.runID)
	},
	"stop-experiment-run": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.StopExperimentRun(ctx, o.projectID, o.experimentID, o.runID)
	},
	"stop-experiment-runs": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.StopExperimentRuns(ctx, o.projectID, o.experimentID)
	},
	"delete-experiment-run": func(ctx context.Context, c *litmus.Client, o options) (any, error) {
		return nil, c.DeleteExperimentRun(ctx, o.projectID, o.experimentID, o.runID)
	},
	"server-version": func(ctx context.Context, c *litmus.Client, _ options) (any, error) {
		return c.ServerVersion(ctx)
	},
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

	var o options
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	host := flags.String("host", "", "control plane URL (LITMUS_CHAOS_HOST)")
	token := flags.String("token", "", "API token (LITMUS_CHAOS_TOKEN, or LITMUS_CHAOS_USERNAME and LITMUS_CHAOS_PASSWORD)")
	flags.StringVar(&o.projectID, "project-id", "", "project ID")
	flags.StringVar(&o.environmentID, "environment-id", "", "environment ID")
	flags.StringVar(&o.infrastructureID, "infrastructure-id", "", "infrastructure ID")
	flags.StringVar(&o.username, "username", "", "username")
	flags.StringVar(&o.userID, "user-id", "", "user ID")
	flags.StringVar(&o.hubID, "hub-id", "", "hub ID")
	flags.StringVar(&o.category, "category", "", "category of a fault, as printed by list-faults")
	flags.StringVar(&o.fault, "fault", "", "name of a fault in the manifest of the experiment")
	flags.IntVar(&o.days, "days", 30, "days until a token expires")
	flags.StringVar(&o.pod, "pod", "", "pod of a step of an experiment run")
	flags.StringVar(&o.faultPod, "fault-pod", "", "pod that injects the fault")
	flags.StringVar(&o.runnerPod, "runner-pod", "", "pod that runs the fault")
	flags.StringVar(&o.faultNamespace, "fault-namespace", "", "namespace of the fault pod and the runner pod")
	flags.StringVar(&o.group, "group", "", "API group of Kubernetes objects, such as apps; empty for pods")
	flags.StringVar(&o.version, "version", "v1", "API version of Kubernetes objects")
	flags.StringVar(&o.resource, "resource", "", "type of Kubernetes objects, such as pods or deployments")
	flags.StringVar(&o.repository, "repository", "", "account in the image registry")
	flags.StringVar(&o.secret, "secret", "", "pull secret of a private image registry")
	flags.StringVar(&o.url, "url", "", "URL of a git repository or, for a remote hub, of a zip file")
	flags.StringVar(&o.branch, "branch", "", "branch of a git repository")
	flags.StringVar(&o.auth, "auth", "", "login to a git repository: NONE, TOKEN (LITMUS_CHAOS_GIT_TOKEN), BASIC (-username and LITMUS_CHAOS_GIT_PASSWORD) or SSH (-ssh-key-file)")
	flags.StringVar(&o.sshKeyFile, "ssh-key-file", "", "file with the private key for a git repository")
	flags.StringVar(&o.email, "email", "", "email of the user")
	flags.StringVar(&o.role, "role", "", "role in the project (Owner, Executor or Viewer) or, to create a user, admin or user")
	flags.StringVar(&o.name, "name", "", "name to set or filter by")
	flags.StringVar(&o.description, "description", "", "description to set or filter by")
	flags.StringVar(&o.kind, "type", "", "environment type (PROD or NON_PROD), probe type (httpProbe, cmdProbe, promProbe or k8sProbe), schedule type (CRON or NON_CRON), step type (such as ChaosEngine) or image registry type (public or private)")
	flags.StringVar(&o.experimentID, "experiment-id", "", "experiment ID")
	flags.StringVar(&o.runID, "run-id", "", "experiment run ID")
	flags.StringVar(&o.notifyID, "notify-id", "", "notify ID, as printed by run-experiment")
	flags.StringVar(&o.mode, "mode", "", "probe mode: SOT, EOT, Edge, Continuous or OnChaos")
	flags.StringVar(&o.file, "file", "", "JSON file with a probe, as printed by get-probe, or with the manifest of an experiment")
	flags.StringVar(&o.scope, "scope", "", "infrastructure scope: cluster or namespace")
	flags.StringVar(&o.namespace, "namespace", "", "namespace to install the agent in, or of the secret of an image registry")
	flags.StringVar(&o.serviceAccount, "service-account", "", "service account of the agent")
	flags.Var(&o.tags, "tag", "tag; repeat for more")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	o.set = map[string]bool{}
	flags.Visit(func(f *flag.Flag) { o.set[f.Name] = true })

	client, err := litmus.New(ctx, cmp.Or(*host, os.Getenv("LITMUS_CHAOS_HOST")), litmus.Credentials{
		Token:    cmp.Or(*token, os.Getenv("LITMUS_CHAOS_TOKEN")),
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
