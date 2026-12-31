package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/williamokano/litmus-chaos-thin-client/cmd/litmus/internal/handlers"
)

// stringList is a flag that can be repeated.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(value string) error {
	*l = append(*l, value)
	return nil
}

// connection holds the flags that say how to reach the control plane.
type connection struct{ host, token string }

// parseFlags reads the flags of a command. All commands accept the same ones.
func parseFlags(command string, args []string) (c connection, o handlers.Options, err error) {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.StringVar(&c.host, "host", "", "control plane URL (LITMUS_CHAOS_HOST)")
	flags.StringVar(&c.token, "token", "", "API token (LITMUS_CHAOS_TOKEN, or LITMUS_CHAOS_USERNAME and LITMUS_CHAOS_PASSWORD)")
	flags.StringVar(&o.ProjectID, "project-id", "", "project ID")
	flags.StringVar(&o.EnvironmentID, "environment-id", "", "environment ID")
	flags.StringVar(&o.InfrastructureID, "infrastructure-id", "", "infrastructure ID")
	flags.StringVar(&o.Username, "username", "", "username")
	flags.StringVar(&o.UserID, "user-id", "", "user ID")
	flags.StringVar(&o.HubID, "hub-id", "", "hub ID")
	flags.StringVar(&o.Category, "category", "", "category of a fault, as printed by list-faults")
	flags.StringVar(&o.Fault, "fault", "", "name of a fault in the manifest of the experiment")
	flags.IntVar(&o.Days, "days", 30, "days until a token expires")
	flags.StringVar(&o.Pod, "pod", "", "pod of a step of an experiment run")
	flags.StringVar(&o.FaultPod, "fault-pod", "", "pod that injects the fault")
	flags.StringVar(&o.RunnerPod, "runner-pod", "", "pod that runs the fault")
	flags.StringVar(&o.FaultNamespace, "fault-namespace", "", "namespace of the fault pod and the runner pod")
	flags.StringVar(&o.Group, "group", "", "API group of Kubernetes objects, such as apps; empty for pods")
	flags.StringVar(&o.Version, "version", "v1", "API version of Kubernetes objects")
	flags.StringVar(&o.Resource, "resource", "", "type of Kubernetes objects, such as pods or deployments")
	flags.StringVar(&o.Repository, "repository", "", "account in the image registry")
	flags.StringVar(&o.Secret, "secret", "", "pull secret of a private image registry")
	flags.StringVar(&o.URL, "url", "", "URL of a git repository or, for a remote hub, of a zip file")
	flags.StringVar(&o.Branch, "branch", "", "branch of a git repository")
	flags.StringVar(&o.Auth, "auth", "", "login to a git repository: NONE, TOKEN (LITMUS_CHAOS_GIT_TOKEN), BASIC (-username and LITMUS_CHAOS_GIT_PASSWORD) or SSH (-ssh-key-file)")
	flags.StringVar(&o.SSHKeyFile, "ssh-key-file", "", "file with the private key for a git repository")
	flags.StringVar(&o.Email, "email", "", "email of the user")
	flags.StringVar(&o.Role, "role", "", "role in the project (Owner, Executor or Viewer) or, to create a user, admin or user")
	flags.StringVar(&o.Name, "name", "", "name to set or filter by")
	flags.StringVar(&o.Description, "description", "", "description to set or filter by")
	flags.StringVar(&o.Kind, "type", "", "environment type (PROD or NON_PROD), probe type (httpProbe, cmdProbe, promProbe or k8sProbe), schedule type (CRON or NON_CRON), step type (such as ChaosEngine) or image registry type (public or private)")
	flags.StringVar(&o.ExperimentID, "experiment-id", "", "experiment ID")
	flags.StringVar(&o.RunID, "run-id", "", "experiment run ID")
	flags.StringVar(&o.NotifyID, "notify-id", "", "notify ID, as printed by run-experiment")
	flags.StringVar(&o.Mode, "mode", "", "probe mode: SOT, EOT, Edge, Continuous or OnChaos")
	flags.StringVar(&o.File, "file", "", "JSON file with a probe, as printed by get-probe, or with the manifest of an experiment")
	flags.StringVar(&o.Scope, "scope", "", "infrastructure scope: cluster or namespace")
	flags.StringVar(&o.Namespace, "namespace", "", "namespace to install the agent in, or of the secret of an image registry")
	flags.StringVar(&o.ServiceAccount, "service-account", "", "service account of the agent")
	flags.Var((*stringList)(&o.Tags), "tag", "tag; repeat for more")
	if err := flags.Parse(args); err != nil {
		return c, o, err
	}
	if flags.NArg() > 0 {
		return c, o, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	o.Set = map[string]bool{}
	flags.Visit(func(f *flag.Flag) { o.Set[f.Name] = true })
	return c, o, nil
}
