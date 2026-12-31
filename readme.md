# Litmus Chaos thin client

A small Go client for the [Litmus Chaos](https://litmuschaos.io) control plane, with
no dependencies outside the standard library.

It started as the client of the
[Litmus Chaos Terraform provider](https://github.com/williamokano/terraform-provider-litmus-chaos),
and covers projects, members, users, environments, infrastructure, probes and
experiments without the many dependencies of the official tooling.

It targets **Litmus 3.33.0** and needs **Go 1.27** or later.

## Usage

```shell
go get github.com/williamokano/litmus-chaos-thin-client
```

```go
package main

import (
	"context"
	"fmt"
	"log"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func main() {
	ctx := context.Background()

	client, err := litmus.New(ctx, "https://litmus.example.com", litmus.Credentials{Token: "..."})
	if err != nil {
		log.Fatal(err)
	}

	project, err := client.CreateProject(ctx, litmus.CreateProjectRequest{Name: "payments"})
	if err != nil {
		log.Fatal(err)
	}

	environment, err := client.CreateEnvironment(ctx, project.ID, litmus.CreateEnvironmentRequest{
		Name: "staging",
		Type: litmus.EnvironmentTypeNonProd,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(environment.ID)
}
```

`Credentials` also takes a `Username` and `Password`, which are exchanged for a session
token that expires. Prefer an API token for anything long-running.

### Errors

Errors reported by Litmus are `*litmus.APIError`, with the status, code and message.
`errors.Is(err, litmus.ErrNotFound)` tells a missing user or environment apart.

## What it covers

| Area           | Operations                                                                                                                   |
|----------------|------------------------------------------------------------------------------------------------------------------------------|
| Projects       | create, get, list, rename, delete                                                                                            |
| Members        | list, list who can be invited, invite, change role, remove; accept, decline and list own invitations; get own role; leave    |
| Users          | create, get, find by username, list, deactivate, reactivate, reset password; update own profile and password                 |
| API tokens     | create, list, delete; log out                                                                                                |
| Statistics     | experiments by resiliency score, runs by phase, infrastructures by state                                                     |
| Environments   | create, get, list, update, delete                                                                                            |
| Infrastructure | register, get, list, get the manifest of the agent, delete; get the versions of the agent that work                          |
| Hubs           | create from git or a zip file, get, list, update, sync, delete; list and get their faults and experiments; create an SSH key |
| GitOps         | get, enable, update, disable                                                                                                 |
| Image registry | get, update                                                                                                                  |
| Probes         | create, get, list, update, delete, get the manifest; get their history, and their results in a run                           |
| Experiments    | create, get, list, update, run, pause and resume a schedule, delete                                                          |
| Live           | watch infrastructures connect and disconnect; read the logs of a run; list the namespaces and objects of a cluster           |
| Runs           | get, find by notify ID, list, stop, delete                                                                                   |

Compared with
[litmusctl](https://github.com/litmuschaos/litmusctl), this client can also create and
update probes, update environments and hubs, pause schedules, and stop, follow and delete runs.
It does not read YAML manifests, call `kubectl` or keep accounts in a file.

### Litmus behaviour worth knowing

- A user has to change their initial password before creating projects, the default
  admin included.
- Getting a project that does not exist never answers `ErrNotFound`. Admins get a generic
  server error, and other users the same "unauthorized" as for a project they are not a
  member of. `GetProjectRole` can tell, for any user: it answers `ErrNotFound` for a
  missing project, and an empty role for one the user has not joined, even if invited.
- In the list of members, the username of whoever created the project is their display
  name, which is empty for the default admin. Rely on the user ID.
- Environment IDs are unique across all projects. The default ID comes from the name,
  so set `ID` when names can repeat.
- Deleting a project leaves its environments behind, out of reach and with their IDs
  still taken. Delete the environments first.
- Updating an environment that does not exist reports success.
- Registering an infrastructure returns the manifest of its agent, with credentials.
  Nothing runs until you apply it: `get-infrastructure-manifest … | kubectl apply -f -`.
- Agents only find the control plane from its own cluster, unless the
  `CHAOS_GRAPH_QL_ENDPOINT` variable of the GraphQL server has an address they can reach,
  such as `https://litmus.example.com/api`.
- HTTP probes never return the body, body path or content type of a POST request. Set
  them again when updating such a probe, or they are lost.
- Creating a hub reports success even if Litmus cannot clone the repository. Check
  `IsAvailable` afterwards. For hubs from a zip file it is always false.
- Updating a hub replaces everything, so send the credentials again.
- Two API tokens with the same lifetime that a user creates within the same second are
  the same token, so deleting one revokes both. The login session counts as a one-day
  token.
- Logs, namespaces and objects come from the agent of an infrastructure, so it has to be
  connected. When an agent fails to get them it does not answer, and the client gives up
  after the timeout of its HTTP client, 30 seconds by default.
- GitOps cannot be enabled on Litmus 3.33.0, which fails with "is a directory"
  ([litmus#5602](https://github.com/litmuschaos/litmus/issues/5602)). The client was
  tested with 3.28.0, where it works.
- A project has exactly one image registry, created with it. Litmus has operations to
  create and delete them, but creating one always fails, even after deleting the other,
  so this client leaves them out.
- Creating, updating and running experiments needs an infrastructure whose agent is
  connected.
- Manifests of experiments are JSON. Convert YAML with `yq -o json`. Keep the
  ChaosEngine inside it as YAML: Litmus removes any `}}` from it, which breaks compact
  JSON.
- Every ChaosEngine needs a `probeRef` annotation or probes of its own.
- Updating an experiment that does not exist, or stopping a run that does not exist,
  reports success.
- Users cannot be deleted, only deactivated, and admins cannot edit their details.

## Command line

`cmd/litmus` runs single operations and prints JSON:

```shell
export LITMUS_CHAOS_HOST=http://localhost:1337
export LITMUS_CHAOS_TOKEN=... # or LITMUS_CHAOS_USERNAME and LITMUS_CHAOS_PASSWORD

go run ./cmd/litmus list-projects
go run ./cmd/litmus create-environment -project-id "$ID" -name staging -type NON_PROD -tag team-a
```

Run it without arguments to list the commands. Passwords to set come from
`LITMUS_CHAOS_NEW_PASSWORD`, to keep them out of the process list. Read it from a prompt
to keep it out of the shell history too:

```shell
read -rs LITMUS_CHAOS_NEW_PASSWORD && export LITMUS_CHAOS_NEW_PASSWORD
go run ./cmd/litmus update-password
unset LITMUS_CHAOS_NEW_PASSWORD
```

`delete-token` reads the token to delete from `LITMUS_CHAOS_OLD_TOKEN`.

`watch-infrastructures` prints an event per line until Ctrl+C.

The secrets for private git repositories come from `LITMUS_CHAOS_GIT_TOKEN`,
`LITMUS_CHAOS_GIT_PASSWORD` or the file in `-ssh-key-file`, depending on `-auth`.

Probes are read and written as JSON, so one can be edited and sent back:

```shell
go run ./cmd/litmus get-probe -project-id "$ID" -name web > probe.json
go run ./cmd/litmus update-probe -project-id "$ID" -file probe.json
```

Running an experiment prints a notify ID, which finds the run:

```shell
NOTIFY_ID=$(go run ./cmd/litmus run-experiment -project-id "$ID" -experiment-id "$EXPERIMENT_ID")
go run ./cmd/litmus get-experiment-run -project-id "$ID" -notify-id "$NOTIFY_ID"
```

## Upgrading from v0.3.0

Every import changes to `github.com/williamokano/litmus-chaos-thin-client`, package
`litmus`, and every call takes a `context.Context` first.

It needs Go 1.27, up from 1.21. The programs in `cmd`, such as `cmd/fetch-users`, are now
commands of [`cmd/litmus`](#command-line), such as `list-users`.

| v0.3.0                                            | Now                                                   |
|---------------------------------------------------|-------------------------------------------------------|
| `client.NewClientFromCredentials(host, creds)`    | `litmus.New(ctx, host, creds)`                        |
| `client.NewLitmusClient(host, token)`             | `litmus.New(ctx, host, litmus.Credentials{Token: …})` |
| `client.LitmusClient`, `client.LitmusCredentials` | `litmus.Client`, `litmus.Credentials`                 |
| `LITMUS_CHAOS_GRAPHQL_PATH`                       | `litmus.WithGraphQLPath(path)`                        |
| `CreateProject(name)`                             | `CreateProject(ctx, CreateProjectRequest{Name: name})` |
| `GetProjectById(id)`                              | `GetProject(ctx, id)`                                 |
| `UpdateProjectName(id, name)`                     | `RenameProject(ctx, id, name)`, returns only an error |
| `FetchUsers()`                                    | `ListUsers(ctx)`                                      |
| `GetEnvironmentByID(project, id)`                 | `GetEnvironment(ctx, project, id)`                    |
| `ListEnvironments(…)` returning a slice           | `ListEnvironments(ctx, …)` returning a page and total |
| `UpdateEnvironmentRequest` with plain fields      | pointers: nil keeps the current value                 |

## Code layout

The client is one package at the root of the module, with a file per resource
(`project.go`, `probe.go`, `hub.go`…) that holds both its types and its methods. Other
well-known Go clients are laid out the same way:

- [slack-go/slack](https://github.com/slack-go/slack), the closest match: one package at
  the root, a file per area, and the methods directly on `Client`.
- [digitalocean/godo](https://github.com/digitalocean/godo): one package at the root and a
  file per resource, with the methods grouped in services such as `client.Droplets`.
- [google/go-github](https://github.com/google/go-github): like godo, but the package is
  in the `github` folder.

The command line is separate. `cmd/litmus/main.go` maps each command to its handler, and
`cmd/litmus/internal/handlers` implements them, in files named after those of the client.

To add a command, write a `Handler` there, add it to the map, and add a case to
`TestCommands` in `main_test.go`, which fails for commands without one. A new flag needs a
field in `handlers.Options` and a line in `flags.go`.

## Development

```shell
make test              # unit tests
make lint              # golangci-lint
make up                # local Litmus on http://localhost:1337, needs Docker
make test-integration  # every test, against that Litmus
make down              # stop it and delete its data
```

Set `LITMUS_VERSION` to try another release, or `ci` for the development version:
`LITMUS_VERSION=ci make up`.

Tests come in three layers, from fastest to closest to reality:

1. **Unit** (`client_test.go`, `live_test.go`): transport, WebSocket, errors, options and
   edge cases.
2. **Contract** (`contract_test.go`): the exact requests and results of every operation,
   and that every failure reaches the caller. An operation without one fails the tests.
3. **Integration** (`integration_test.go`): whole scenarios against a real Litmus,
   including permissions, API tokens and the behaviours listed above. A small stand-in
   for the agent (`agent_test.go`) makes experiments run without Kubernetes.

Releases are cut by running the *Release* workflow, which picks the version from the
commit messages.
