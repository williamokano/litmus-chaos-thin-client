# Litmus Chaos thin client

A small Go client for the [Litmus Chaos](https://litmuschaos.io) control plane, with
no dependencies outside the standard library.

It exists for the
[Litmus Chaos Terraform provider](https://github.com/williamokano/terraform-provider-litmus-chaos),
which needs project, member and user management without the many dependencies of the
official tooling. For running experiments, see
[litmusctl](https://github.com/litmuschaos/litmusctl) and
[litmus-go-sdk](https://github.com/litmuschaos/litmus-go-sdk).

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

| Area           | Operations                                                                                                   |
|----------------|--------------------------------------------------------------------------------------------------------------|
| Projects       | create, get, list, rename, delete                                                                            |
| Members        | list, invite, change role, remove; accept, decline and list own invitations; leave                           |
| Users          | create, get, find by username, list, deactivate, reactivate, reset password; update own profile and password |
| Environments   | create, get, list, update, delete                                                                            |
| Infrastructure | register, get, list, get the manifest of the agent, delete                                                   |
| Probes         | create, get, list, update, delete, get the manifest                                                          |

Experiments, hubs and GitOps are not covered.

### Litmus behaviour worth knowing

- A user has to change their initial password before creating projects, the default
  admin included.
- Getting a project that does not exist answers a generic server error, so it cannot be
  told apart with `ErrNotFound`.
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
- Users cannot be deleted, only deactivated, and admins cannot edit their details.

## Command line

`cmd/litmus` runs single operations and prints JSON:

```shell
export LITMUS_CHAOS_HOST=http://localhost:1337
export LITMUS_CHAOS_TOKEN=... # or LITMUS_CHAOS_USERNAME and LITMUS_CHAOS_PASSWORD

go run ./cmd/litmus list-projects
go run ./cmd/litmus create-environment -project-id "$ID" -name staging -type NON_PROD -tag team-a
```

Probes are read and written as JSON, so one can be edited and sent back:

```shell
go run ./cmd/litmus get-probe -project-id "$ID" -name web > probe.json
go run ./cmd/litmus update-probe -project-id "$ID" -file probe.json
```

## Upgrading from v0.3.0

Every import changes to `github.com/williamokano/litmus-chaos-thin-client`, package
`litmus`, and every call takes a `context.Context` first.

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

1. **Unit** (`client_test.go`): transport, errors, options and edge cases.
2. **Contract** (`contract_test.go`): the exact requests and results of every operation,
   and that every failure reaches the caller. An operation without one fails the tests.
3. **Integration** (`integration_test.go`): whole scenarios against a real Litmus,
   including permissions, API tokens and the behaviours listed above.

Releases are cut by running the *Release* workflow, which picks the version from the
commit messages.
