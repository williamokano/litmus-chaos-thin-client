//go:build integration

package litmus

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	initialPassword = "litmus"
	password        = "Litmus@123"
)

// admin returns a client for the stack in dev/compose.yaml, changing the initial
// password on first use because Litmus demands it.
func admin(t *testing.T) *Client {
	t.Helper()
	host := cmp.Or(os.Getenv("LITMUS_CHAOS_HOST"), "http://localhost:1337")
	client, err := New(t.Context(), host, Credentials{Username: "admin", Password: password})
	if err == nil {
		return client
	}
	client, err = New(t.Context(), host, Credentials{Username: "admin", Password: initialPassword})
	must(t, err)
	_, err = client.CreateProject(t.Context(), CreateProjectRequest{Name: "too early"})
	if _, ok := errors.AsType[*APIError](err); !ok {
		t.Fatalf("project creation with the initial password: got %v", err)
	}
	must(t, client.UpdatePassword(t.Context(), initialPassword, password))
	return client
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func hasStatus(err error, status int) bool {
	apiErr, ok := errors.AsType[*APIError](err)
	return ok && apiErr.StatusCode == status
}

func newProject(t *testing.T, c *Client) *Project {
	t.Helper()
	project, err := c.CreateProject(t.Context(), CreateProjectRequest{Name: "it-" + rand.Text(), Description: "demo", Tags: []string{"x"}})
	must(t, err)
	return project
}

// newUser creates a user who has already changed the initial password.
func newUser(t *testing.T, c *Client) (*User, *Client) {
	t.Helper()
	user, err := c.CreateUser(t.Context(), CreateUserRequest{
		Username: "u" + rand.Text(), Password: "Initial@123", Role: RoleUser, Email: "jane@example.com", Name: "Jane",
	})
	must(t, err)
	client, err := New(t.Context(), c.baseURL, Credentials{Username: user.Username, Password: "Initial@123"})
	must(t, err)
	must(t, client.UpdatePassword(t.Context(), "Initial@123", password))
	return user, client
}

func TestIntegrationProjects(t *testing.T) {
	c := admin(t)
	created := newProject(t, c)
	if time.Since(created.CreatedAt.Time).Abs() > time.Minute {
		t.Errorf("createdAt = %v", created.CreatedAt)
	}

	if _, err := c.CreateProject(t.Context(), CreateProjectRequest{Name: created.Name}); !hasStatus(err, http.StatusBadRequest) {
		t.Errorf("duplicate name: got %v", err)
	}

	renamed := created.Name + "-renamed"
	must(t, c.RenameProject(t.Context(), created.ID, renamed))
	project, err := c.GetProject(t.Context(), created.ID)
	must(t, err)
	if project.Name != renamed || project.Description != "demo" || len(project.Tags) != 1 || len(project.Members) != 1 {
		t.Errorf("project = %+v", project)
	}

	list, err := c.ListProjects(t.Context(), ListProjectsRequest{Name: renamed})
	must(t, err)
	if list.Total != 1 || list.Projects[0].ID != created.ID {
		t.Errorf("list = %+v", list)
	}

	must(t, c.DeleteProject(t.Context(), created.ID))
	list, err = c.ListProjects(t.Context(), ListProjectsRequest{Name: renamed})
	must(t, err)
	if list.Total != 0 {
		t.Errorf("list after delete = %+v", list)
	}
}

func TestIntegrationUsers(t *testing.T) {
	c := admin(t)
	created, own := newUser(t, c)

	user, err := c.FindUserByUsername(t.Context(), created.Username)
	must(t, err)
	if user.ID != created.ID || user.Role != RoleUser || user.Email != "jane@example.com" || user.IsInitialLogin {
		t.Errorf("user = %+v", user)
	}
	if _, err := c.FindUserByUsername(t.Context(), "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing username: got %v", err)
	}
	if _, err := c.GetUser(t.Context(), "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing user: got %v", err)
	}

	must(t, own.UpdateProfile(t.Context(), UpdateProfileRequest{Name: "Jane Doe"}))
	user, err = own.FindUserByUsername(t.Context(), created.Username)
	must(t, err)
	if user.Name != "Jane Doe" || user.Email != "jane@example.com" {
		t.Errorf("user after update = %+v", user)
	}
	if _, err := own.ListUsers(t.Context()); err == nil {
		t.Error("list users as non-admin: expected an error")
	}
	users, err := c.ListUsers(t.Context())
	must(t, err)
	if len(users) < 2 {
		t.Errorf("users = %+v", users)
	}

	login := func(password string) error {
		_, err := New(t.Context(), c.baseURL, Credentials{Username: created.Username, Password: password})
		return err
	}
	must(t, c.ResetPassword(t.Context(), created.Username, "Another@123"))
	must(t, login("Another@123"))
	must(t, c.DeactivateUser(t.Context(), created.Username))
	if login("Another@123") == nil {
		t.Error("login of deactivated user: expected an error")
	}
	user, err = c.GetUser(t.Context(), created.ID)
	must(t, err)
	if user.DeactivatedAt.IsZero() {
		t.Error("deactivatedAt is not set")
	}
	must(t, c.ReactivateUser(t.Context(), created.Username))
	must(t, login("Another@123"))
}

func TestIntegrationMembers(t *testing.T) {
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()
	user, own := newUser(t, c)

	check := func(step string, role MemberRole, state InvitationState) {
		t.Helper()
		var active MemberRole
		if state == InvitationAccepted {
			active = role
		}
		got, err := own.GetProjectRole(t.Context(), project.ID)
		must(t, err)
		if got != active {
			t.Errorf("%s: own role = %q, want %q", step, got, active)
		}
		members, err := c.ListMembers(t.Context(), project.ID)
		must(t, err)
		for _, member := range members {
			if member.UserID == user.ID {
				if member.Role != role || member.Invitation != state {
					t.Errorf("%s: member = %+v", step, member)
				}
				return
			}
		}
		if state != "" {
			t.Errorf("%s: user is not listed", step)
		}
	}

	must(t, c.InviteMember(t.Context(), project.ID, user.ID, MemberRoleViewer))
	check("invite", MemberRoleViewer, InvitationPending)
	invitations, err := own.ListInvitations(t.Context())
	must(t, err)
	if len(invitations) != 1 || invitations[0].ProjectID != project.ID || invitations[0].Role != MemberRoleViewer {
		t.Errorf("invitations = %+v", invitations)
	}
	must(t, own.DeclineInvitation(t.Context(), project.ID))
	check("decline", MemberRoleViewer, InvitationDeclined)

	must(t, c.InviteMember(t.Context(), project.ID, user.ID, MemberRoleExecutor))
	must(t, own.AcceptInvitation(t.Context(), project.ID))
	check("accept", MemberRoleExecutor, InvitationAccepted)
	must(t, c.UpdateMemberRole(t.Context(), project.ID, user.ID, MemberRoleViewer))
	check("update role", MemberRoleViewer, InvitationAccepted)
	must(t, own.LeaveProject(t.Context(), project.ID))
	check("leave", MemberRoleViewer, InvitationExited)

	must(t, c.InviteMember(t.Context(), project.ID, user.ID, MemberRoleViewer))
	must(t, c.RemoveMember(t.Context(), project.ID, user.ID))
	check("remove", "", "")

	if err := c.LeaveProject(t.Context(), project.ID); err == nil {
		t.Error("last owner leaving: expected an error")
	}
}

func TestIntegrationEnvironments(t *testing.T) {
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()

	// Environment IDs are unique across projects.
	suffix := rand.Text()
	firstID, otherID := "my_"+suffix, "other_"+suffix

	created, err := c.CreateEnvironment(t.Context(), project.ID, CreateEnvironmentRequest{
		Name: "my " + suffix, Type: EnvironmentTypeProd, Description: "keep me", Tags: []string{"a", "b"},
	})
	must(t, err)
	if created.ID != firstID {
		t.Errorf("environment = %+v", created)
	}
	_, err = c.CreateEnvironment(t.Context(), project.ID, CreateEnvironmentRequest{Name: "other " + suffix, Type: EnvironmentTypeNonProd})
	must(t, err)

	for name, test := range map[string]struct {
		request ListEnvironmentsRequest
		want    []string
	}{
		"ids":  {ListEnvironmentsRequest{IDs: []string{otherID}}, []string{otherID}},
		"name": {ListEnvironmentsRequest{Filter: &EnvironmentFilter{Name: "^MY"}}, []string{firstID}},
		"type": {ListEnvironmentsRequest{Filter: &EnvironmentFilter{Type: EnvironmentTypeNonProd}}, []string{otherID}},
		"tags": {ListEnvironmentsRequest{Filter: &EnvironmentFilter{Tags: []string{"a"}}}, []string{firstID}},
		"sort": {
			ListEnvironmentsRequest{Sort: &EnvironmentSort{Field: EnvironmentSortByName, Ascending: true}},
			[]string{firstID, otherID},
		},
	} {
		list, err := c.ListEnvironments(t.Context(), project.ID, test.request)
		must(t, err)
		if len(list.Environments) != len(test.want) || list.Total != len(test.want) {
			t.Errorf("%s: list = %+v", name, list)
			continue
		}
		for i, id := range test.want {
			if list.Environments[i].ID != id {
				t.Errorf("%s: list = %+v", name, list)
			}
		}
	}
	page, err := c.ListEnvironments(t.Context(), project.ID, ListEnvironmentsRequest{Pagination: &Pagination{Page: 0, Limit: 1}})
	must(t, err)
	if len(page.Environments) != 1 || page.Total != 2 {
		t.Errorf("page = %+v", page)
	}

	must(t, c.UpdateEnvironment(t.Context(), project.ID, UpdateEnvironmentRequest{ID: firstID, Name: new("renamed")}))
	environment, err := c.GetEnvironment(t.Context(), project.ID, firstID)
	must(t, err)
	if environment.Name != "renamed" || environment.Description != "keep me" || len(environment.Tags) != 2 || environment.Type != EnvironmentTypeProd {
		t.Errorf("after rename = %+v", environment)
	}
	if environment.CreatedAt.IsZero() || environment.CreatedBy.Username != "admin" {
		t.Errorf("audit = %+v", environment.Audit)
	}
	must(t, c.UpdateEnvironment(t.Context(), project.ID, UpdateEnvironmentRequest{ID: firstID, Description: new(""), Tags: []string{}}))
	environment, err = c.GetEnvironment(t.Context(), project.ID, firstID)
	must(t, err)
	if environment.Description != "" || len(environment.Tags) != 0 || environment.Name != "renamed" {
		t.Errorf("after clear = %+v", environment)
	}
	must(t, c.DeleteEnvironment(t.Context(), project.ID, firstID))
	must(t, c.DeleteEnvironment(t.Context(), project.ID, otherID))
	if _, err := c.GetEnvironment(t.Context(), project.ID, firstID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted environment: got %v", err)
	}
}

// API tokens are what the readme recommends, for both the REST and GraphQL services.
func TestIntegrationAPIToken(t *testing.T) {
	c := admin(t)
	name := "it-" + rand.Text()
	// Any other lifetime than the one of a session, or it could be the same token.
	token, err := c.CreateAPIToken(t.Context(), name, 30)
	must(t, err)
	tokens, err := c.ListAPITokens(t.Context())
	must(t, err)
	i := slices.IndexFunc(tokens, func(token APIToken) bool { return token.Name == name })
	if i < 0 || tokens[i].Token != token || time.Since(tokens[i].CreatedAt.Time).Abs() > time.Hour ||
		(time.Until(tokens[i].ExpiresAt.Time)-30*24*time.Hour).Abs() > 2*time.Hour {
		t.Errorf("tokens = %+v", tokens)
	}

	withToken, err := New(t.Context(), c.baseURL, Credentials{Token: token})
	must(t, err)
	project := newProject(t, withToken)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()
	_, err = withToken.ListEnvironments(t.Context(), project.ID, ListEnvironmentsRequest{})
	must(t, err)

	must(t, c.DeleteAPIToken(t.Context(), token))
	if _, err := withToken.ListUsers(t.Context()); !hasStatus(err, http.StatusUnauthorized) {
		t.Errorf("deleted token: got %v", err)
	}
	tokens, err = c.ListAPITokens(t.Context())
	must(t, err)
	if slices.ContainsFunc(tokens, func(token APIToken) bool { return token.Name == name }) {
		t.Errorf("tokens = %+v", tokens)
	}

	invalid, err := New(t.Context(), c.baseURL, Credentials{Token: "invalid"})
	must(t, err)
	if _, err := invalid.ListUsers(t.Context()); !hasStatus(err, http.StatusUnauthorized) {
		t.Errorf("invalid token: got %v", err)
	}
}

func TestIntegrationLogout(t *testing.T) {
	// With a user of its own, as parallel sessions of one user can share a token.
	_, c := newUser(t, admin(t))
	_, err := c.ListProjects(t.Context(), ListProjectsRequest{})
	must(t, err)
	must(t, c.Logout(t.Context()))
	if _, err := c.ListProjects(t.Context(), ListProjectsRequest{}); !hasStatus(err, http.StatusUnauthorized) {
		t.Errorf("after logging out: got %v", err)
	}
}

func TestIntegrationPermissions(t *testing.T) {
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()
	user, own := newUser(t, c)

	if _, err := own.GetProject(t.Context(), project.ID); !hasStatus(err, http.StatusUnauthorized) {
		t.Errorf("get project as a stranger: got %v", err)
	}
	if _, err := own.ListEnvironments(t.Context(), project.ID, ListEnvironmentsRequest{}); err == nil {
		t.Error("list environments as a stranger: expected an error")
	}

	must(t, c.InviteMember(t.Context(), project.ID, user.ID, MemberRoleViewer))
	must(t, own.AcceptInvitation(t.Context(), project.ID))
	_, err := own.GetProject(t.Context(), project.ID)
	must(t, err)
	_, err = own.ListEnvironments(t.Context(), project.ID, ListEnvironmentsRequest{})
	must(t, err)
	if err := own.RenameProject(t.Context(), project.ID, "mine"); !hasStatus(err, http.StatusUnauthorized) {
		t.Errorf("rename as a viewer: got %v", err)
	}
	if err := own.DeleteProject(t.Context(), project.ID); !hasStatus(err, http.StatusUnauthorized) {
		t.Errorf("delete as a viewer: got %v", err)
	}
	_, err = own.CreateEnvironment(t.Context(), project.ID, CreateEnvironmentRequest{Name: rand.Text(), Type: EnvironmentTypeProd})
	if err == nil {
		t.Error("create environment as a viewer: expected an error")
	}
	if err := c.InviteMember(t.Context(), project.ID, user.ID, MemberRoleViewer); !hasStatus(err, http.StatusBadRequest) {
		t.Errorf("invite a member again: got %v", err)
	}
}

func newEnvironment(t *testing.T, c *Client, project *Project) *Environment {
	t.Helper()
	environment, err := c.CreateEnvironment(t.Context(), project.ID, CreateEnvironmentRequest{Name: rand.Text(), Type: EnvironmentTypeNonProd})
	must(t, err)
	return environment
}

func TestIntegrationInfrastructures(t *testing.T) {
	c := admin(t)
	version, err := c.ServerVersion(t.Context())
	must(t, err)
	if version == "" {
		t.Error("server version is empty")
	}
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()
	environment := newEnvironment(t, c, project)
	defer func() { must(t, c.DeleteEnvironment(t.Context(), project.ID, environment.ID)) }()

	registration, err := c.RegisterInfrastructure(t.Context(), project.ID, RegisterInfrastructureRequest{
		Name: "first", EnvironmentID: environment.ID, Scope: InfrastructureScopeNamespace, Namespace: "chaos", Tags: []string{"a"},
		NodeSelector: "disk=ssd", Tolerations: []Toleration{{Key: "chaos", Operator: "Exists", Effect: "NoSchedule", Seconds: new(5)}},
	})
	must(t, err)
	if registration.Token == "" || !strings.Contains(registration.Manifest, registration.ID) || !strings.Contains(registration.Manifest, "namespace: chaos") {
		t.Errorf("registration = %+v", registration)
	}
	_, err = c.RegisterInfrastructure(t.Context(), project.ID, RegisterInfrastructureRequest{
		Name: "second", EnvironmentID: environment.ID, Scope: InfrastructureScopeCluster,
	})
	must(t, err)

	manifest, err := c.GetInfrastructureManifest(t.Context(), project.ID, registration.ID)
	must(t, err)
	if !strings.Contains(manifest, registration.ID) {
		t.Error("manifest does not mention the infrastructure")
	}
	infrastructure, err := c.GetInfrastructure(t.Context(), project.ID, registration.ID)
	must(t, err)
	if infrastructure.Name != "first" || infrastructure.Namespace != "chaos" || infrastructure.ServiceAccount != "litmus" ||
		infrastructure.EnvironmentID != environment.ID || infrastructure.IsActive || infrastructure.CreatedAt.IsZero() {
		t.Errorf("infrastructure = %+v", infrastructure)
	}

	for name, test := range map[string]struct {
		request ListInfrastructuresRequest
		total   int
		length  int
	}{
		"all":         {ListInfrastructuresRequest{}, 2, 2},
		"page":        {ListInfrastructuresRequest{Pagination: &Pagination{Limit: 1}}, 2, 1},
		"environment": {ListInfrastructuresRequest{EnvironmentIDs: []string{environment.ID}}, 2, 2},
		"scope":       {ListInfrastructuresRequest{Filter: &InfrastructureFilter{Scope: InfrastructureScopeCluster}}, 1, 1},
		"name, tags":  {ListInfrastructuresRequest{Filter: &InfrastructureFilter{Name: "FIR", Tags: []string{"a"}}}, 1, 1},
		"active":      {ListInfrastructuresRequest{Filter: &InfrastructureFilter{IsActive: new(true)}}, 0, 0},
	} {
		list, err := c.ListInfrastructures(t.Context(), project.ID, test.request)
		must(t, err)
		if list.Total != test.total || len(list.Infrastructures) != test.length {
			t.Errorf("%s: list = %+v", name, list)
		}
	}

	must(t, c.DeleteInfrastructure(t.Context(), project.ID, registration.ID))
	if _, err := c.GetInfrastructure(t.Context(), project.ID, registration.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted infrastructure: got %v", err)
	}
	if err := c.DeleteInfrastructure(t.Context(), project.ID, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing infrastructure: got %v", err)
	}
}

func TestIntegrationProbes(t *testing.T) {
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()

	settings := ProbeSettings{Timeout: "2s", Interval: "1s", Attempts: 3, Retries: 2, PollingInterval: "1s", EvaluationTimeout: "9s", StopOnFailure: true}
	delayed := settings
	delayed.InitialDelay = "4s"
	comparator := Comparator{Type: "int", Criteria: ">=", Value: "1"}
	specs := map[ProbeType]ProbeSpec{
		ProbeTypeHTTP: {Name: "http", Description: "d", Tags: []string{"a"}, HTTP: &HTTPProbe{
			ProbeSettings: delayed, URL: "http://x", InsecureSkipVerify: true, Method: HTTPMethod{Get: &HTTPGet{Criteria: "==", ResponseCode: "200"}},
		}},
		ProbeTypeCommand:    {Name: "command", Command: &CommandProbe{ProbeSettings: delayed, Command: "ls", Comparator: comparator, Source: `{"image":"busybox"}`}},
		ProbeTypePrometheus: {Name: "prometheus", Prometheus: &PrometheusProbe{ProbeSettings: delayed, Endpoint: "http://p", Query: "up", QueryPath: "/q", Comparator: comparator}},
		ProbeTypeKubernetes: {Name: "kubernetes", Kubernetes: &KubernetesProbe{
			ProbeSettings: settings, Group: "apps", Version: "v1", Resource: "deployments", Namespace: "n", ResourceNames: "r",
			FieldSelector: "f=1", LabelSelector: "l=1", Operation: "present",
		}},
	}
	for kind, spec := range specs {
		_, err := c.CreateProbe(t.Context(), project.ID, spec)
		must(t, err)
		probe, err := c.GetProbe(t.Context(), project.ID, spec.Name)
		must(t, err)
		if probe.Type != kind || probe.CreatedAt.IsZero() || !reflect.DeepEqual(probe.ProbeSpec, spec) {
			t.Errorf("probe = %+v, want %+v", probe, spec)
		}
		manifest, err := c.GetProbeManifest(t.Context(), project.ID, spec.Name, ProbeModeContinuous)
		must(t, err)
		if !strings.Contains(manifest, string(kind)) || !strings.Contains(manifest, "Continuous") {
			t.Errorf("manifest = %s", manifest)
		}
	}
	if _, err := c.CreateProbe(t.Context(), project.ID, specs[ProbeTypeHTTP]); err == nil {
		t.Error("a duplicate probe was created")
	}

	for name, test := range map[string]struct {
		request ListProbesRequest
		length  int
	}{
		"all":     {ListProbesRequest{}, 4},
		"names":   {ListProbesRequest{Names: []string{"http", "command", "missing"}}, 2},
		"pattern": {ListProbesRequest{NamePattern: "^k"}, 1},
		"types":   {ListProbesRequest{Types: []ProbeType{ProbeTypeHTTP, ProbeTypePrometheus}}, 2},
	} {
		probes, err := c.ListProbes(t.Context(), project.ID, test.request)
		must(t, err)
		if len(probes) != test.length {
			t.Errorf("%s: probes = %+v", name, probes)
		}
	}

	replacement := ProbeSpec{Name: "http", HTTP: &HTTPProbe{URL: "http://y", Method: HTTPMethod{Get: &HTTPGet{}}}}
	must(t, c.UpdateProbe(t.Context(), project.ID, replacement))
	probe, err := c.GetProbe(t.Context(), project.ID, "http")
	must(t, err)
	if !reflect.DeepEqual(probe.ProbeSpec, replacement) {
		t.Errorf("updated probe = %+v", probe)
	}

	must(t, c.DeleteProbe(t.Context(), project.ID, "http"))
	_, err = c.GetProbe(t.Context(), project.ID, "http")
	for name, err := range map[string]error{
		"get": err, "update": c.UpdateProbe(t.Context(), project.ID, replacement), "delete": c.DeleteProbe(t.Context(), project.ID, "http"),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s a deleted probe: got %v", name, err)
		}
	}
}

// workflow returns a manifest with one fault, which uses a probe.
func workflow(t *testing.T, name, schedule, probe string) string {
	t.Helper()
	// It has to be YAML: Litmus removes any "}}" from it, which breaks JSON.
	engine := `
apiVersion: litmuschaos.io/v1alpha1
kind: ChaosEngine
metadata:
  generateName: pod-delete
  annotations:
    probeRef: '[{"name":"` + probe + `","mode":"SOT"}]'
spec:
  experiments:
    - name: pod-delete
      spec: {}
`
	kind := "Workflow"
	spec := map[string]any{"entrypoint": "fault", "templates": []any{map[string]any{
		"name": "fault", "inputs": map[string]any{"artifacts": []any{map[string]any{"name": "fault", "path": "/tmp/fault.yaml", "raw": map[string]any{"data": engine}}}},
	}}}
	if schedule != "" {
		kind, spec = "CronWorkflow", map[string]any{"schedule": schedule, "workflowSpec": spec}
	}
	manifest, err := json.Marshal(map[string]any{
		"apiVersion": "argoproj.io/v1alpha1", "kind": kind, "metadata": map[string]any{"name": name, "namespace": "litmus"}, "spec": spec,
	})
	must(t, err)
	return string(manifest)
}

func TestIntegrationExperiments(t *testing.T) {
	c := admin(t)
	ctx := t.Context()
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()
	environment := newEnvironment(t, c, project)
	defer func() { must(t, c.DeleteEnvironment(t.Context(), project.ID, environment.ID)) }()
	registration, err := c.RegisterInfrastructure(ctx, project.ID, RegisterInfrastructureRequest{
		Name: "infra", EnvironmentID: environment.ID, Scope: InfrastructureScopeCluster,
	})
	must(t, err)
	probe := "web-" + rand.Text()
	_, err = c.CreateProbe(ctx, project.ID, ProbeSpec{Name: probe, HTTP: &HTTPProbe{
		ProbeSettings: ProbeSettings{Timeout: "1s", Interval: "1s"}, URL: "http://web", Method: HTTPMethod{Get: &HTTPGet{Criteria: "==", ResponseCode: "200"}},
	}})
	must(t, err)

	spec := ExperimentSpec{InfrastructureID: registration.ID, Description: "d", Tags: []string{"a"}, Manifest: workflow(t, "first", "", probe)}
	if _, err := c.CreateExperiment(ctx, project.ID, spec); err == nil {
		t.Error("an experiment was created on an inactive infrastructure")
	}
	agent := connectAgent(t, c, project.ID, registration)
	infrastructures, err := c.GetInfrastructureStats(ctx, project.ID)
	must(t, err)
	if want := (InfrastructureStats{Total: 1, Active: 1, Confirmed: 1}); *infrastructures != want {
		t.Errorf("infrastructure stats = %+v", infrastructures)
	}
	id, err := c.CreateExperiment(ctx, project.ID, spec)
	must(t, err)
	experiment, err := c.GetExperiment(ctx, project.ID, id)
	must(t, err)
	if experiment.Name != "first" || experiment.Description != "d" || !reflect.DeepEqual(experiment.Tags, spec.Tags) || experiment.Schedule != "" ||
		experiment.Infrastructure.ID != registration.ID || !reflect.DeepEqual(experiment.Weights, []FaultWeight{{"pod-delete", 10}}) || len(experiment.RecentRuns) != 0 {
		t.Errorf("experiment = %+v", experiment)
	}

	// A run goes from queued to running to completed.
	notifyID, err := c.RunExperiment(ctx, project.ID, id)
	must(t, err)
	phase := func(want RunPhase) *ExperimentRun {
		t.Helper()
		run, err := c.FindExperimentRunByNotifyID(ctx, project.ID, notifyID)
		must(t, err)
		if run.Phase != want || run.ExperimentID != id || run.NotifyID != notifyID {
			t.Errorf("run = %+v, want phase %s", run, want)
		}
		return run
	}
	phase(RunPhaseQueued)
	manifest := agent.next("create")
	first := rand.Text()
	agent.report(manifest, first, RunPhaseRunning, nil)
	phase(RunPhaseRunning)
	agent.report(manifest, first, RunPhaseCompleted, map[string]any{"node": map[string]any{"name": "fault", "type": "ChaosEngine", "chaosData": map[string]any{
		"engineName": "pod-delete-x", "experimentVerdict": "Pass", "probeSuccessPercentage": "50",
		"chaosResult": map[string]any{"status": map[string]any{"probeStatuses": []any{map[string]any{
			"name": probe, "type": "httpProbe", "mode": "SOT", "status": map[string]any{"verdict": "Passed", "description": "200 OK"},
		}}}},
	}}})
	phase(RunPhaseCompleted)
	run, err := c.GetExperimentRun(ctx, project.ID, first)
	must(t, err)
	if run.ID != first || run.ResiliencyScore != 50 || run.TotalFaults != 1 || run.FaultsPassed != 1 || run.Sequence != 1 {
		t.Errorf("completed run = %+v", run)
	}

	results, err := c.ListProbeResults(ctx, project.ID, first, "fault")
	must(t, err)
	if len(results) != 1 || results[0].Probe.HTTP == nil || results[0].Mode != ProbeModeStartOfTest ||
		results[0].Status != (ProbeStatus{ProbeVerdictPassed, "200 OK"}) {
		t.Errorf("probe results = %+v", results)
	}
	history, err := c.GetProbeHistory(ctx, project.ID, probe)
	must(t, err)
	if history.TotalRuns != 1 || len(history.Faults) != 1 || history.Faults[0].Fault != "fault" || len(history.Faults[0].Executions) != 1 {
		t.Fatalf("history = %+v", history)
	}
	if last := history.Faults[0].Executions[0]; last.Status.Verdict != ProbeVerdictPassed || last.Experiment.ID != id || last.Experiment.UpdatedAt.IsZero() {
		t.Errorf("last execution = %+v", last)
	}
	runs, err := c.GetExperimentRunStats(ctx, project.ID)
	must(t, err)
	if want := (ExperimentRunStats{Total: 1, Completed: 1}); *runs != want {
		t.Errorf("run stats = %+v", runs)
	}
	stats, err := c.GetExperimentStats(ctx, project.ID)
	must(t, err)
	if want := []ResiliencyScoreBucket{{From: 40, Count: 1}}; stats.Total != 1 || !reflect.DeepEqual(stats.ByResiliencyScore, want) {
		t.Errorf("experiment stats = %+v", stats)
	}

	if err := c.StopExperimentRuns(ctx, project.ID, id); err == nil {
		t.Error("runs were stopped when none was in progress")
	}
	for name, stop := range map[string]func(string) error{
		"one": func(run string) error { return c.StopExperimentRun(ctx, project.ID, id, run) },
		"all": func(string) error { return c.StopExperimentRuns(ctx, project.ID, id) },
	} {
		notifyID, err = c.RunExperiment(ctx, project.ID, id)
		must(t, err)
		run := rand.Text()
		agent.report(agent.next("create"), run, RunPhaseRunning, nil)
		must(t, stop(run))
		agent.next("workflow_run_stop")
		if phase(RunPhaseStopped); t.Failed() {
			t.Fatalf("stopping %s failed", name)
		}
	}

	spec.Manifest, spec.Tags = workflow(t, "renamed", "", probe), nil
	must(t, c.UpdateExperiment(ctx, project.ID, id, spec))
	agent.next("update")
	experiment, err = c.GetExperiment(ctx, project.ID, id)
	must(t, err)
	if experiment.Name != "renamed" || len(experiment.Tags) != 0 || len(experiment.RecentRuns) != 3 || experiment.RecentRuns[2].ID != first {
		t.Errorf("updated experiment = %+v", experiment)
	}

	// Schedules can be paused, and nothing else.
	spec.Manifest = workflow(t, "nightly", "0 0 * * *", probe)
	nightly, err := c.CreateExperiment(ctx, project.ID, spec)
	must(t, err)
	if run, err := c.RunExperiment(ctx, project.ID, nightly); err != nil || run != "" {
		t.Errorf("scheduled run = %q, error = %v", run, err)
	}
	agent.next("create")
	for _, enabled := range []bool{false, true} {
		must(t, c.SetExperimentScheduleEnabled(ctx, project.ID, nightly, enabled))
		if paused := strings.Contains(agent.next("update"), `"suspend":true`); paused == enabled {
			t.Errorf("enabled = %t, paused = %t", enabled, paused)
		}
	}
	if err := c.SetExperimentScheduleEnabled(ctx, project.ID, id, false); !errors.Is(err, ErrNoSchedule) {
		t.Errorf("pause without schedule: got %v", err)
	}

	for name, test := range map[string]struct {
		request       ListExperimentsRequest
		total, length int
	}{
		"all":            {ListExperimentsRequest{}, 2, 2},
		"IDs":            {ListExperimentsRequest{IDs: []string{id}}, 1, 1},
		"page":           {ListExperimentsRequest{Pagination: &Pagination{Limit: 1}}, 2, 1},
		"scheduled":      {ListExperimentsRequest{Filter: &ExperimentFilter{ScheduleType: ScheduleTypeCron, Name: "^night"}}, 1, 1},
		"not scheduled":  {ListExperimentsRequest{Filter: &ExperimentFilter{ScheduleType: ScheduleTypeNonCron}}, 1, 1},
		"inactive":       {ListExperimentsRequest{Filter: &ExperimentFilter{InfrastructureActive: new(false)}}, 0, 0},
		"infrastructure": {ListExperimentsRequest{Filter: &ExperimentFilter{InfrastructureID: registration.ID}}, 2, 2},
	} {
		list, err := c.ListExperiments(ctx, project.ID, test.request)
		must(t, err)
		if list.Total != test.total || len(list.Experiments) != test.length {
			t.Errorf("%s: list = %+v", name, list)
		}
	}
	for name, test := range map[string]struct {
		request       ListExperimentRunsRequest
		total, length int
	}{
		"all":        {ListExperimentRunsRequest{}, 3, 3},
		"IDs":        {ListExperimentRunsRequest{IDs: []string{first}}, 1, 1},
		"experiment": {ListExperimentRunsRequest{ExperimentIDs: []string{nightly}}, 0, 0},
		"page":       {ListExperimentRunsRequest{Pagination: &Pagination{Limit: 1}}, 3, 1},
		"phase":      {ListExperimentRunsRequest{Filter: &ExperimentRunFilter{ExperimentName: "^ren", Phases: []RunPhase{RunPhaseStopped}}}, 2, 2},
	} {
		list, err := c.ListExperimentRuns(ctx, project.ID, test.request)
		must(t, err)
		if list.Total != test.total || len(list.Runs) != test.length {
			t.Errorf("runs, %s: list = %+v", name, list)
		}
	}

	must(t, c.DeleteExperimentRun(ctx, project.ID, id, first))
	if _, err := c.GetExperimentRun(ctx, project.ID, first); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted run: got %v", err)
	}
	must(t, c.DeleteExperiment(ctx, project.ID, id))
	if _, err := c.GetExperiment(ctx, project.ID, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted experiment: got %v", err)
	}
	for _, missing := range []string{id, "missing"} {
		if err := c.DeleteExperiment(ctx, project.ID, missing); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleting experiment %s again: got %v", missing, err)
		}
	}
}

// A failure here means that Litmus changed: update the readme and the docs.
func TestIntegrationDocumentedQuirks(t *testing.T) {
	c := admin(t)
	first, second := newProject(t, c), newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), second.ID)) }()
	_, stranger := newUser(t, c)
	role, err := stranger.GetProjectRole(t.Context(), first.ID)
	must(t, err)
	if role != "" {
		t.Errorf("role of a stranger = %q", role)
	}

	request := CreateEnvironmentRequest{Name: rand.Text(), Type: EnvironmentTypeProd}
	environment, err := c.CreateEnvironment(t.Context(), first.ID, request)
	must(t, err)
	if _, err := c.CreateEnvironment(t.Context(), second.ID, request); err == nil {
		t.Error("environment IDs can repeat across projects")
	}
	must(t, c.DeleteEnvironment(t.Context(), first.ID, environment.ID))
	_, err = c.CreateEnvironment(t.Context(), first.ID, request)
	must(t, err) // deletion frees the ID

	if err := c.UpdateEnvironment(t.Context(), first.ID, UpdateEnvironmentRequest{ID: "missing", Name: new("x")}); err != nil {
		t.Errorf("updating a missing environment fails: %v", err)
	}

	delayed := ProbeSettings{InitialDelay: "1s"}
	created, err := c.CreateProbe(t.Context(), first.ID, ProbeSpec{Name: "a", Kubernetes: &KubernetesProbe{ProbeSettings: delayed}})
	must(t, err)
	if created.Kubernetes.InitialDelay != "" {
		t.Error("Kubernetes probes keep their initial delay")
	}
	created, err = c.CreateProbe(t.Context(), first.ID, ProbeSpec{Name: "b", HTTP: &HTTPProbe{Method: HTTPMethod{Post: &HTTPPost{Body: "x"}}}})
	must(t, err)
	if created.HTTP.Method.Post.Body != "" {
		t.Error("HTTP probes return the body of POST requests")
	}

	must(t, c.DeleteProject(t.Context(), first.ID))
	if _, err := c.CreateEnvironment(t.Context(), second.ID, request); err == nil {
		t.Error("deleting a project frees the IDs of its environments")
	}
	if _, err := c.GetProject(t.Context(), first.ID); !hasStatus(err, http.StatusInternalServerError) || errors.Is(err, ErrNotFound) {
		t.Errorf("getting a missing project: got %v", err)
	}
	if _, err := stranger.GetProject(t.Context(), first.ID); !hasStatus(err, http.StatusUnauthorized) {
		t.Errorf("getting a missing project as a stranger: got %v", err)
	}
	if _, err := stranger.ListMembers(t.Context(), first.ID); !hasStatus(err, http.StatusUnauthorized) {
		t.Errorf("listing the members of a missing project as a stranger: got %v", err)
	}
	for name, client := range map[string]*Client{"admin": c, "stranger": stranger} {
		if _, err := client.GetProjectRole(t.Context(), first.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("role of the %s in a missing project: got %v", name, err)
		}
	}
}

func TestIntegrationHubs(t *testing.T) {
	const (
		repository = "https://github.com/litmuschaos/chaos-charts"
		archive    = repository + "/archive/refs/heads/master.zip"
	)
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()

	hubs, err := c.ListHubs(t.Context(), project.ID, ListHubsRequest{})
	must(t, err)
	if len(hubs) != 1 || !hubs[0].IsDefault {
		t.Fatalf("hubs = %+v", hubs)
	}
	standard, err := c.GetHub(t.Context(), project.ID, hubs[0].ID)
	must(t, err)
	if standard.Name != "Litmus ChaosHub" {
		t.Errorf("default hub = %+v", standard)
	}
	if err := c.DeleteHub(t.Context(), project.ID, standard.ID); err == nil {
		t.Error("the default hub was deleted")
	}

	// A repository out of reach is saved all the same.
	broken := HubSpec{Name: "git", URL: "http://127.0.0.1:1/none", Branch: "master", Tags: []string{"a"}}
	id, err := c.CreateHub(t.Context(), project.ID, broken)
	must(t, err)
	hub, err := c.GetHub(t.Context(), project.ID, id)
	must(t, err)
	if hub.IsAvailable || hub.URL != broken.URL || hub.AuthType != GitAuthTypeNone || hub.CreatedAt.IsZero() {
		t.Errorf("hub = %+v", hub)
	}
	if err := c.SyncHub(t.Context(), project.ID, id); err == nil {
		t.Error("a hub out of reach was synced")
	}

	// Updating it clones the new address, and clears what is not sent.
	must(t, c.UpdateHub(t.Context(), project.ID, id, HubSpec{Name: "git", Description: "fixed", URL: repository, Branch: "master"}))
	must(t, c.SyncHub(t.Context(), project.ID, id))
	hubs, err = c.ListHubs(t.Context(), project.ID, ListHubsRequest{Filter: &HubFilter{Name: "GIT"}})
	must(t, err)
	if len(hubs) != 2 || !hubs[1].IsAvailable || hubs[1].Description != "fixed" || len(hubs[1].Tags) != 0 || hubs[1].Faults == 0 {
		t.Fatalf("hubs = %+v", hubs)
	}

	categories, err := c.ListFaults(t.Context(), project.ID, id)
	must(t, err)
	found := false
	for _, category := range categories {
		for _, fault := range category.Faults {
			found = found || category.Name == "kubernetes" && fault.Name == "pod-delete" && fault.Description != ""
		}
	}
	if !found {
		t.Errorf("categories = %+v", categories)
	}
	fault, err := c.GetFault(t.Context(), project.ID, id, "kubernetes", "pod-delete")
	must(t, err)
	if !strings.Contains(fault.Manifest, "kind: ChaosExperiment") || !strings.Contains(fault.Engine, "kind: ChaosEngine") || fault.Description == "" {
		t.Errorf("fault = %+v", fault)
	}
	if _, err := c.GetFault(t.Context(), project.ID, id, "kubernetes", "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing fault: got %v", err)
	}
	experiments, err := c.ListPredefinedExperiments(t.Context(), project.ID, id)
	must(t, err)
	if len(experiments) != hubs[1].Experiments {
		t.Errorf("%d experiments, hub = %+v", len(experiments), hubs[1])
	}
	experiment, err := c.GetPredefinedExperiment(t.Context(), project.ID, id, "pod-delete")
	must(t, err)
	if !strings.Contains(experiment.Manifest, "kind: Workflow") || experiment.Description == "" {
		t.Errorf("experiment = %+v", experiment)
	}
	if _, err := c.GetPredefinedExperiment(t.Context(), project.ID, id, "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing experiment: got %v", err)
	}

	// The name matches the folder inside the file.
	remoteID, err := c.CreateRemoteHub(t.Context(), project.ID, RemoteHubSpec{Name: "chaos-charts-master", URL: archive})
	must(t, err)
	must(t, c.SyncHub(t.Context(), project.ID, remoteID))
	remote, err := c.GetHub(t.Context(), project.ID, remoteID)
	must(t, err)
	if remote.IsAvailable || remote.Faults == 0 {
		t.Errorf("remote hub = %+v", remote)
	}
	must(t, c.UpdateHub(t.Context(), project.ID, remoteID, HubSpec{Name: remote.Name, Description: "zip", URL: archive}))

	for _, id := range []string{id, remoteID} {
		must(t, c.DeleteHub(t.Context(), project.ID, id))
		if _, err := c.GetHub(t.Context(), project.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleted hub: got %v", err)
		}
	}
}

func TestIntegrationSSHKey(t *testing.T) {
	key, err := admin(t).GenerateSSHKey(t.Context())
	must(t, err)
	if !strings.HasPrefix(key.Public, "ssh-rsa ") || !strings.Contains(key.Private, "PRIVATE KEY") {
		t.Errorf("public key = %q", key.Public)
	}
}

func TestIntegrationInvitableUsers(t *testing.T) {
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()
	user, _ := newUser(t, c)
	invitable := func() bool {
		users, err := c.ListInvitableUsers(t.Context(), project.ID)
		must(t, err)
		return slices.ContainsFunc(users, func(u User) bool { return u.ID == user.ID && u.Username == user.Username })
	}
	if !invitable() {
		t.Error("a new user cannot be invited")
	}
	must(t, c.InviteMember(t.Context(), project.ID, user.ID, MemberRoleViewer))
	if invitable() {
		t.Error("an invited user can be invited again")
	}
	versions, err := c.GetAgentVersions(t.Context(), project.ID)
	must(t, err)
	if versions.Latest == "" || !slices.Contains(versions.Compatible, versions.Latest) {
		t.Errorf("versions = %+v", versions)
	}
	if _, err := c.GetProbeHistory(t.Context(), project.ID, "none"); err == nil {
		t.Error("a missing probe has a history")
	}
}

func TestIntegrationGitOps(t *testing.T) {
	const url = "http://git/cgi-bin/git/repo.git" // from dev/git-server.sh
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()

	expect := func(want GitOps) {
		t.Helper()
		got, err := c.GetGitOps(t.Context(), project.ID)
		must(t, err)
		if *got != want {
			t.Errorf("GitOps = %+v, want %+v", *got, want)
		}
	}
	expect(GitOps{})
	must(t, c.DisableGitOps(t.Context(), project.ID))

	byToken := GitOpsSpec{URL: url, Branch: "main", GitAuth: GitAuth{Type: GitAuthTypeToken, Token: "wrong"}}
	if err := c.UpdateGitOps(t.Context(), project.ID, byToken); err == nil {
		t.Error("GitOps was updated before enabling it")
	}
	if err := c.EnableGitOps(t.Context(), project.ID, byToken); err == nil || !strings.Contains(err.Error(), "authentication required") {
		t.Errorf("wrong token: got %v", err)
	}
	expect(GitOps{})

	byToken.Token = "secret"
	err := c.EnableGitOps(t.Context(), project.ID, byToken)
	if err != nil && strings.Contains(err.Error(), "is a directory") {
		t.Skip("this Litmus cannot enable GitOps: https://github.com/litmuschaos/litmus/issues/5602")
	}
	must(t, err)
	expect(GitOps{Enabled: true, URL: url, Branch: "main", AuthType: GitAuthTypeToken})

	must(t, c.UpdateGitOps(t.Context(), project.ID, GitOpsSpec{
		URL: url, Branch: "other", GitAuth: GitAuth{Type: GitAuthTypeBasic, Username: "litmus", Password: "secret"},
	}))
	expect(GitOps{Enabled: true, URL: url, Branch: "other", AuthType: GitAuthTypeBasic})
	must(t, c.DisableGitOps(t.Context(), project.ID))
	expect(GitOps{})
}

func TestIntegrationImageRegistry(t *testing.T) {
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()

	registry, err := c.GetImageRegistry(t.Context(), project.ID)
	must(t, err)
	if registry.ID == "" || !registry.Spec.IsDefault || registry.Spec.Repository != "litmuschaos" || registry.Spec.Type != ImageRegistryTypePublic {
		t.Errorf("registry = %+v", registry)
	}
	want := ImageRegistrySpec{
		Name: "registry.example.com", Repository: "chaos", Type: ImageRegistryTypePrivate, SecretName: "pull", SecretNamespace: "litmus",
	}
	must(t, c.UpdateImageRegistry(t.Context(), project.ID, want))
	updated, err := c.GetImageRegistry(t.Context(), project.ID)
	must(t, err)
	if updated.ID != registry.ID || updated.Spec != want {
		t.Errorf("registry = %+v", updated)
	}
}

func TestIntegrationLive(t *testing.T) {
	c := admin(t)
	project := newProject(t, c)
	defer func() { must(t, c.DeleteProject(t.Context(), project.ID)) }()
	environment := newEnvironment(t, c, project)
	defer func() { must(t, c.DeleteEnvironment(t.Context(), project.ID, environment.ID)) }()

	events := make(chan InfrastructureEvent, 10)
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	go func() {
		defer close(events)
		for event, err := range c.WatchInfrastructures(ctx, project.ID) {
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					t.Error(err)
				}
				return
			}
			events <- event
		}
	}()
	time.Sleep(200 * time.Millisecond) // the server does not tell when it starts to watch

	registration, err := c.RegisterInfrastructure(t.Context(), project.ID, RegisterInfrastructureRequest{
		Name: "infra", EnvironmentID: environment.ID, Scope: InfrastructureScopeCluster,
	})
	must(t, err)
	logs := PodLogsRequest{InfrastructureID: registration.ID, RunID: "r", Pod: "step", Namespace: "litmus", StepType: "ChaosEngine"}
	pods := KubernetesResource{Version: "v1", Resource: "pods"}
	for name, err := range map[string]error{
		"logs":       second(c.GetPodLogs(t.Context(), logs)),
		"namespaces": second(c.ListNamespaces(t.Context(), registration.ID)),
		"objects":    second(c.ListKubernetesObjects(t.Context(), registration.ID, "default", pods)),
	} {
		if !errors.Is(err, ErrNotConnected) {
			t.Errorf("%s without an agent: got %v", name, err)
		}
	}

	agent := connectAgent(t, c, project.ID, registration)
	for _, want := range []string{"New Infra", "Infra Live"} {
		if event := <-events; event.Name != want || event.ID == "" || event.Infrastructure.ID != registration.ID {
			t.Errorf("event = %+v, want %s", event, want)
		}
	}
	stop()
	if event, open := <-events; open {
		t.Errorf("unexpected event %+v", event)
	}

	go agent.answer("logs", "podLog", "PodLog", map[string]any{
		"experimentRunID": "r", "podName": "step", "podType": "ChaosEngine", "log": `{"mainLogs":"a\\nb","chaosLogs":{"fault":"c"}}`,
	})
	gotLogs, err := c.GetPodLogs(t.Context(), logs)
	must(t, err)
	if want := (&PodLogs{Step: "a\nb", Fault: map[string]string{"fault": "c"}}); !reflect.DeepEqual(gotLogs, want) {
		t.Errorf("logs = %+v", gotLogs)
	}
	go agent.answer("namespace", "kubeNamespace", "KubeNamespaceData", map[string]any{"kubeNamespace": `[{"name":"default"}]`})
	namespaces, err := c.ListNamespaces(t.Context(), registration.ID)
	must(t, err)
	if !reflect.DeepEqual(namespaces, []string{"default"}) {
		t.Errorf("namespaces = %v", namespaces)
	}
	go agent.answer("kubeobject", "kubeObj", "KubeObjectData", map[string]any{
		"kubeObj": `{"namespace":"litmus","data":[{"name":"web","labels":["app=web"]}]}`,
	})
	objects, err := c.ListKubernetesObjects(t.Context(), registration.ID, "default", pods)
	must(t, err)
	if !reflect.DeepEqual(objects, []KubernetesObject{{"web", []string{"app=web"}}}) {
		t.Errorf("objects = %+v", objects)
	}
}
