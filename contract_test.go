package litmus

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	userJSON = `{"updatedAt":0,"createdAt":1798671754772,"createdBy":{"userID":"","username":"","email":""},
		"userID":"u1","username":"jane","salt":"","email":"jane@example.com","name":"Jane","role":"user","isInitialLogin":true}`
	memberJSON      = `{"userID":"u1","username":"jane","email":"","name":"","role":"Viewer","invitation":"Pending","joinedAt":1798671754772}`
	projectJSON     = `{"projectID":"p1","name":"demo","members":[` + memberJSON + `],"state":"active","createdAt":1798671754772}`
	environmentJSON = `{"projectID":"p1","environmentID":"e1","name":"env","description":"d","tags":["a"],"type":"PROD",
		"infraIDs":null,"isRemoved":false,"createdAt":"1798671754772","createdBy":{"userID":"","username":"admin","email":""}}`
	infrastructureJSON = `{"projectID":"p1","environmentID":"e1","infraID":"i1","name":"infra","description":"","tags":[],
		"platformName":"Others","infraScope":"cluster","infraNamespace":"litmus","serviceAccount":"litmus","isInfraConfirmed":true,
		"isActive":true,"version":"3.33.0","noOfExperiments":null,"noOfExperimentRuns":2,
		"createdAt":"1798671754772","createdBy":{"userID":"","username":"admin","email":""}}`
	probeJSON = `{"projectID":"p1","name":"probe","description":"","tags":[],"type":"httpProbe","referencedBy":null,
		"kubernetesHTTPProperties":{"probeTimeout":"2s","interval":"1s","attempt":3,"retry":null,"probePollingInterval":null,"stopOnFailure":true,
		"url":"http://x","insecureSkipVerify":null,"method":{"get":{"criteria":"==","responseCode":"200"},"post":null}},
		"kubernetesCMDProperties":null,"promProperties":null,"k8sProperties":null,
		"createdAt":"1798671754772","createdBy":{"userID":"","username":"admin","email":""}}`
	done = `{"message":"successful"}`
)

var (
	created     = Audit{CreatedAt: Time{time.UnixMilli(1798671754772)}}
	user        = User{Audit: created, ID: "u1", Username: "jane", Email: "jane@example.com", Name: "Jane", Role: RoleUser, IsInitialLogin: true}
	member      = Member{UserID: "u1", Username: "jane", Role: MemberRoleViewer, Invitation: InvitationPending, JoinedAt: created.CreatedAt}
	project     = Project{Audit: created, ID: "p1", Name: "demo", State: "active", Members: []Member{member}}
	environment = Environment{
		Audit:     Audit{CreatedAt: created.CreatedAt, CreatedBy: UserRef{Username: "admin"}},
		ProjectID: "p1", ID: "e1", Name: "env", Description: "d", Tags: []string{"a"}, Type: EnvironmentTypeProd,
	}
	probe = Probe{
		Audit: environment.Audit, ProjectID: "p1", Type: ProbeTypeHTTP, ProbeSpec: ProbeSpec{Name: "probe", Tags: []string{}, HTTP: &HTTPProbe{
			ProbeSettings: ProbeSettings{Timeout: "2s", Interval: "1s", Attempts: 3, StopOnFailure: true},
			URL:           "http://x", Method: HTTPMethod{Get: &HTTPGet{Criteria: "==", ResponseCode: "200"}},
		}},
	}
	infrastructure = Infrastructure{
		Audit: environment.Audit, ProjectID: "p1", EnvironmentID: "e1", ID: "i1", Name: "infra", Tags: []string{},
		PlatformName: "Others", Scope: InfrastructureScopeCluster, Namespace: "litmus", ServiceAccount: "litmus",
		IsConfirmed: true, IsActive: true, Version: "3.33.0", ExperimentRuns: 2,
	}
)

// contract is what one operation sends to Litmus and makes of its answer. The
// integration tests check that the real server agrees.
type contract struct {
	call      func(context.Context, *Client) (any, error)
	responses []string
	// requests are "METHOD uri body"; for GraphQL, "field variables".
	requests []string
	want     any
}

// action adapts operations that return only an error.
func action(call func(context.Context, *Client) error) func(context.Context, *Client) (any, error) {
	return func(ctx context.Context, c *Client) (any, error) { return nil, call(ctx, c) }
}

var contracts = map[string]contract{
	"CreateProject": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.CreateProject(ctx, CreateProjectRequest{Name: "demo", Description: "d", Tags: []string{"a"}})
		},
		[]string{`{"data":` + projectJSON + `}`},
		[]string{`POST /auth/create_project {"projectName":"demo","description":"d","tags":["a"]}`},
		new(func() Project { p := project; p.Description, p.Tags = "d", []string{"a"}; return p }()),
	},
	"CreateProject with only a name": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.CreateProject(ctx, CreateProjectRequest{Name: "demo"})
		},
		[]string{`{"data":` + projectJSON + `}`},
		[]string{`POST /auth/create_project {"projectName":"demo"}`}, &project,
	},
	"GetProject": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetProject(ctx, "p1") },
		[]string{`{"data":` + projectJSON + `}`}, []string{`GET /auth/get_project/p1`}, &project,
	},
	"ListProjects": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListProjects(ctx, ListProjectsRequest{}) },
		[]string{`{"data":{"projects":[` + projectJSON + `],"totalNumberOfProjects":7}}`},
		[]string{`GET /auth/list_projects`}, &ProjectList{Projects: []Project{project}, Total: 7},
	},
	"RenameProject": {
		action(func(ctx context.Context, c *Client) error { return c.RenameProject(ctx, "p1", "new") }),
		[]string{done}, []string{`POST /auth/update_project_name {"projectID":"p1","projectName":"new"}`}, nil,
	},
	"DeleteProject": {
		action(func(ctx context.Context, c *Client) error { return c.DeleteProject(ctx, "p1") }),
		[]string{done}, []string{`POST /auth/delete_project/p1`}, nil,
	},

	"ListMembers": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListMembers(ctx, "p1") },
		[]string{`{"data":[` + memberJSON + `]}`}, []string{`GET /auth/get_project_members/p1/all`}, []Member{member},
	},
	"InviteMember": {
		action(func(ctx context.Context, c *Client) error { return c.InviteMember(ctx, "p1", "u1", MemberRoleViewer) }),
		[]string{`{"data":` + memberJSON + `}`},
		[]string{`POST /auth/send_invitation {"projectID":"p1","userID":"u1","role":"Viewer"}`}, nil,
	},
	"UpdateMemberRole": {
		action(func(ctx context.Context, c *Client) error {
			return c.UpdateMemberRole(ctx, "p1", "u1", MemberRoleExecutor)
		}),
		[]string{done}, []string{`POST /auth/update_member_role {"projectID":"p1","userID":"u1","role":"Executor"}`}, nil,
	},
	"RemoveMember": {
		action(func(ctx context.Context, c *Client) error { return c.RemoveMember(ctx, "p1", "u1") }),
		[]string{done}, []string{`POST /auth/remove_invitation {"projectID":"p1","userID":"u1"}`}, nil,
	},
	"ListInvitations": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListInvitations(ctx) },
		[]string{`{"data":[{"projectID":"p1","projectName":"demo","projectOwner":` + memberJSON + `,"invitationRole":"Viewer"}]}`},
		[]string{`GET /auth/list_invitations_with_filters/Pending`},
		[]Invitation{{ProjectID: "p1", ProjectName: "demo", ProjectOwner: member, Role: MemberRoleViewer}},
	},
	"AcceptInvitation": {
		action(func(ctx context.Context, c *Client) error { return c.AcceptInvitation(ctx, "p1") }),
		[]string{done}, []string{`POST /auth/accept_invitation {"projectID":"p1"}`}, nil,
	},
	"DeclineInvitation": {
		action(func(ctx context.Context, c *Client) error { return c.DeclineInvitation(ctx, "p1") }),
		[]string{done}, []string{`POST /auth/decline_invitation {"projectID":"p1"}`}, nil,
	},
	"LeaveProject": {
		action(func(ctx context.Context, c *Client) error { return c.LeaveProject(ctx, "p1") }),
		[]string{`{"role":"Owner"}`, done},
		[]string{`GET /auth/get_project_role/p1`, `POST /auth/leave_project {"projectID":"p1","role":"Owner"}`}, nil,
	},

	"CreateUser": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.CreateUser(ctx, CreateUserRequest{Username: "jane", Password: "pw", Role: RoleUser})
		},
		[]string{userJSON}, []string{`POST /auth/create_user {"username":"jane","password":"pw","role":"user"}`}, &user,
	},
	"GetUser": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetUser(ctx, "u1") },
		[]string{userJSON}, []string{`GET /auth/get_user/u1`}, &user,
	},
	"FindUserByUsername": {
		func(ctx context.Context, c *Client) (any, error) { return c.FindUserByUsername(ctx, "jane doe") },
		[]string{`{"data":{"id":"u1","username":"jane doe","projects":[]}}`, userJSON},
		[]string{`GET /auth/get_user_with_project/jane%20doe`, `GET /auth/get_user/u1`}, &user,
	},
	"ListUsers": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListUsers(ctx) },
		[]string{`[` + userJSON + `]`}, []string{`GET /auth/users`}, []User{user},
	},
	"UpdateProfile": {
		action(func(ctx context.Context, c *Client) error {
			return c.UpdateProfile(ctx, UpdateProfileRequest{Name: "Jane"})
		}),
		[]string{done}, []string{`POST /auth/update/details {"name":"Jane"}`}, nil,
	},
	"UpdatePassword": {
		action(func(ctx context.Context, c *Client) error { return c.UpdatePassword(ctx, "old", "new") }),
		[]string{done}, []string{`POST /auth/update/password {"newPassword":"new","oldPassword":"old"}`}, nil,
	},
	"ResetPassword": {
		action(func(ctx context.Context, c *Client) error { return c.ResetPassword(ctx, "jane", "new") }),
		[]string{done}, []string{`POST /auth/reset/password {"newPassword":"new","username":"jane"}`}, nil,
	},
	"DeactivateUser": {
		action(func(ctx context.Context, c *Client) error { return c.DeactivateUser(ctx, "jane") }),
		[]string{done}, []string{`POST /auth/update/state {"isDeactivate":true,"username":"jane"}`}, nil,
	},
	"ReactivateUser": {
		action(func(ctx context.Context, c *Client) error { return c.ReactivateUser(ctx, "jane") }),
		[]string{done}, []string{`POST /auth/update/state {"isDeactivate":false,"username":"jane"}`}, nil,
	},

	"CreateEnvironment": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.CreateEnvironment(ctx, "p1", CreateEnvironmentRequest{Name: "my env", Type: EnvironmentTypeProd})
		},
		[]string{`{"data":{"createEnvironment":` + environmentJSON + `}}`},
		[]string{`createEnvironment {"projectID":"p1","request":{"environmentID":"my_env","name":"my env","type":"PROD","description":""}}`},
		&environment,
	},
	"CreateEnvironment with an ID": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.CreateEnvironment(ctx, "p1", CreateEnvironmentRequest{ID: "e1", Name: "env", Type: EnvironmentTypeProd, Tags: []string{"a"}})
		},
		[]string{`{"data":{"createEnvironment":` + environmentJSON + `}}`},
		[]string{`createEnvironment {"projectID":"p1","request":{"environmentID":"e1","name":"env","type":"PROD","description":"","tags":["a"]}}`},
		&environment,
	},
	"GetEnvironment": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetEnvironment(ctx, "p1", "e1") },
		[]string{`{"data":{"getEnvironment":` + environmentJSON + `}}`},
		[]string{`getEnvironment {"environmentID":"e1","projectID":"p1"}`}, &environment,
	},
	"ListEnvironments": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.ListEnvironments(ctx, "p1", ListEnvironmentsRequest{
				Pagination: &Pagination{Page: 1, Limit: 2},
				Filter:     &EnvironmentFilter{Type: EnvironmentTypeProd},
				Sort:       &EnvironmentSort{Field: EnvironmentSortByName},
			})
		},
		[]string{`{"data":{"listEnvironments":{"totalNoOfEnvironments":3,"environments":[` + environmentJSON + `]}}}`},
		[]string{`listEnvironments {"projectID":"p1","request":{"pagination":{"page":1,"limit":2},"filter":{"type":"PROD"},"sort":{"field":"NAME","ascending":false}}}`},
		&EnvironmentList{Environments: []Environment{environment}, Total: 3},
	},
	"UpdateEnvironment": {
		action(func(ctx context.Context, c *Client) error {
			return c.UpdateEnvironment(ctx, "p1", UpdateEnvironmentRequest{ID: "e1", Type: new(EnvironmentTypeNonProd)})
		}),
		[]string{`{"data":{"updateEnvironment":"ok"}}`},
		[]string{`updateEnvironment {"projectID":"p1","request":{"environmentID":"e1","type":"NON_PROD"}}`}, nil,
	},
	"DeleteEnvironment": {
		action(func(ctx context.Context, c *Client) error { return c.DeleteEnvironment(ctx, "p1", "e1") }),
		[]string{`{"data":{"deleteEnvironment":"ok"}}`},
		[]string{`deleteEnvironment {"environmentID":"e1","projectID":"p1"}`}, nil,
	},

	"RegisterInfrastructure": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.RegisterInfrastructure(ctx, "p1", RegisterInfrastructureRequest{
				Name: "infra", EnvironmentID: "e1", Scope: InfrastructureScopeCluster,
			})
		},
		[]string{`{"data":{"registerInfra":{"infraID":"i1","name":"infra","token":"t","manifest":"---"}}}`},
		[]string{`registerInfra {"projectID":"p1","request":{"name":"infra","environmentID":"e1","infraScope":"cluster","description":"",` +
			`"platformName":"Others","infraNamespace":"litmus","infraNsExists":false,"serviceAccount":"litmus","infraSaExists":false,` +
			`"skipSsl":false,"infrastructureType":"Kubernetes"}}`},
		&InfrastructureRegistration{ID: "i1", Name: "infra", Token: "t", Manifest: "---"},
	},
	"RegisterInfrastructure with options": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.RegisterInfrastructure(ctx, "p1", RegisterInfrastructureRequest{
				Name: "infra", EnvironmentID: "e1", Scope: InfrastructureScopeNamespace, Description: "d", Tags: []string{"a"},
				PlatformName: "AWS", Namespace: "ns", NamespaceExists: true, ServiceAccount: "sa", ServiceAccountExists: true,
				SkipTLSVerify: true, NodeSelector: "a=b", Tolerations: []Toleration{{Key: "k", Operator: "Exists", Seconds: new(0)}},
			})
		},
		[]string{`{"data":{"registerInfra":{}}}`},
		[]string{`registerInfra {"projectID":"p1","request":{"name":"infra","environmentID":"e1","infraScope":"namespace","description":"d","tags":["a"],` +
			`"platformName":"AWS","infraNamespace":"ns","infraNsExists":true,"serviceAccount":"sa","infraSaExists":true,"skipSsl":true,` +
			`"nodeSelector":"a=b","tolerations":[{"key":"k","operator":"Exists","tolerationSeconds":0}],"infrastructureType":"Kubernetes"}}`},
		&InfrastructureRegistration{},
	},
	"GetInfrastructure": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetInfrastructure(ctx, "p1", "i1") },
		[]string{`{"data":{"listInfras":{"totalNoOfInfras":1,"infras":[` + infrastructureJSON + `]}}}`},
		[]string{`listInfras {"projectID":"p1","request":{"infraIDs":["i1"]}}`}, &infrastructure,
	},
	"ListInfrastructures": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.ListInfrastructures(ctx, "p1", ListInfrastructuresRequest{
				EnvironmentIDs: []string{"e1"}, Filter: &InfrastructureFilter{IsActive: new(false)},
			})
		},
		[]string{`{"data":{"listInfras":{"totalNoOfInfras":3,"infras":[` + infrastructureJSON + `]}}}`},
		[]string{`listInfras {"projectID":"p1","request":{"environmentIDs":["e1"],"filter":{"isActive":false}}}`},
		&InfrastructureList{Infrastructures: []Infrastructure{infrastructure}, Total: 3},
	},
	"GetInfrastructureManifest": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetInfrastructureManifest(ctx, "p1", "i1") },
		[]string{`{"data":{"getInfraManifest":"---"}}`}, []string{`getInfraManifest {"infraID":"i1","projectID":"p1"}`}, "---",
	},
	"DeleteInfrastructure": {
		action(func(ctx context.Context, c *Client) error { return c.DeleteInfrastructure(ctx, "p1", "i1") }),
		[]string{`{"data":{"deleteInfra":"ok"}}`}, []string{`deleteInfra {"infraID":"i1","projectID":"p1"}`}, nil,
	},
	"ServerVersion": {
		func(ctx context.Context, c *Client) (any, error) { return c.ServerVersion(ctx) },
		[]string{`{"data":{"getServerVersion":{"value":"3.33.0"}}}`}, []string{`getServerVersion null`}, "3.33.0",
	},

	"CreateProbe": {
		func(ctx context.Context, c *Client) (any, error) { return c.CreateProbe(ctx, "p1", probe.ProbeSpec) },
		[]string{`{"data":{"addProbe":` + probeJSON + `}}`},
		[]string{`addProbe {"projectID":"p1","request":{"name":"probe","description":"","tags":[],"kubernetesHTTPProperties":{"probeTimeout":"2s",` +
			`"interval":"1s","attempt":3,"stopOnFailure":true,"url":"http://x","method":{"get":{"criteria":"==","responseCode":"200"}},` +
			`"insecureSkipVerify":false},"type":"httpProbe","infrastructureType":"Kubernetes"}}`},
		&probe,
	},
	"GetProbe": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetProbe(ctx, "p1", "probe") },
		[]string{`{"data":{"getProbe":` + probeJSON + `}}`}, []string{`getProbe {"probeName":"probe","projectID":"p1"}`}, &probe,
	},
	"ListProbes": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.ListProbes(ctx, "p1", ListProbesRequest{Names: []string{"probe"}, NamePattern: "^p", Types: []ProbeType{ProbeTypeHTTP}})
		},
		[]string{`{"data":{"listProbes":[` + probeJSON + `]}}`},
		[]string{`listProbes {"filter":{"name":"^p","type":["httpProbe"]},"names":["probe"],"projectID":"p1"}`}, []Probe{probe},
	},
	"UpdateProbe": {
		action(func(ctx context.Context, c *Client) error {
			return c.UpdateProbe(ctx, "p1", ProbeSpec{Name: "probe", Command: &CommandProbe{Command: "ls"}})
		}),
		[]string{`{"data":{"updateProbe":"ok"}}`},
		[]string{`updateProbe {"projectID":"p1","request":{"name":"probe","description":"","kubernetesCMDProperties":{"probeTimeout":"","interval":"",` +
			`"stopOnFailure":false,"command":"ls","comparator":{"type":"","criteria":"","value":""}},"type":"cmdProbe","infrastructureType":"Kubernetes"}}`},
		nil,
	},
	"DeleteProbe": {
		action(func(ctx context.Context, c *Client) error { return c.DeleteProbe(ctx, "p1", "probe") }),
		[]string{`{"data":{"deleteProbe":true}}`}, []string{`deleteProbe {"probeName":"probe","projectID":"p1"}`}, nil,
	},
	"GetProbeManifest": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.GetProbeManifest(ctx, "p1", "probe", ProbeModeEdge)
		},
		[]string{`{"data":{"getProbeYAML":"{}"}}`},
		[]string{`getProbeYAML {"projectID":"p1","request":{"mode":"Edge","probeName":"probe"}}`}, "{}",
	},
}

func (r request) summary(t *testing.T) string {
	t.Helper()
	if r.uri != "/api/query" {
		return strings.TrimSpace(r.method + " " + r.uri + " " + r.body)
	}
	var body struct {
		Query     string
		Variables json.RawMessage
	}
	if err := json.Unmarshal([]byte(r.body), &body); err != nil {
		t.Fatal(err)
	}
	// The field is the first word of the selection: "query (...) { field(...".
	_, selection, _ := strings.Cut(body.Query, "{")
	selection = strings.TrimSpace(selection)
	return selection[:strings.IndexAny(selection, " (")] + " " + string(body.Variables)
}

func TestContracts(t *testing.T) {
	// Every exported operation needs a contract.
	for method := range reflect.TypeFor[*Client]().Methods() {
		if _, ok := contracts[method.Name]; !ok {
			t.Errorf("%s has no contract", method.Name)
		}
	}

	for name, test := range contracts {
		t.Run(name, func(t *testing.T) {
			client, fake := serve(t, http.StatusOK, test.responses...)
			got, err := test.call(t.Context(), client)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("result:\n got %+v\nwant %+v", got, test.want)
			}
			if len(fake.all) != len(test.requests) {
				t.Fatalf("requests = %+v", fake.all)
			}
			for i, request := range fake.all {
				if summary := request.summary(t); summary != test.requests[i] {
					t.Errorf("request %d:\n got %s\nwant %s", i+1, summary, test.requests[i])
				}
				if request.authorization != "Bearer secret" {
					t.Errorf("request %d: authorization = %q", i+1, request.authorization)
				}
				if hasBody := request.body != ""; hasBody != (request.contentType == "application/json") {
					t.Errorf("request %d: content type = %q", i+1, request.contentType)
				}
			}
		})

		// A failure of any request has to reach the caller, and stop the operation.
		for position := range test.requests {
			t.Run(name+"/failure", func(t *testing.T) {
				client, fake := serve(t, http.StatusOK, test.responses...)
				fake.failAt = position + 1
				_, err := test.call(t.Context(), client)
				apiErr, ok := errors.AsType[*APIError](err)
				if !ok || apiErr.Code != "server_error" || apiErr.Message != "boom" {
					t.Errorf("got %v", err)
				}
				if len(fake.all) != position+1 {
					t.Errorf("%d requests were sent", len(fake.all))
				}
			})
		}
	}
}

func TestMissingArguments(t *testing.T) {
	client, fake := serve(t, http.StatusOK, `{}`)
	ctx := t.Context()
	fails := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, ErrMissingArgument) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	second := func(_ any, err error) error { return err }

	fails("CreateProject", second(client.CreateProject(ctx, CreateProjectRequest{})))
	fails("GetProject", second(client.GetProject(ctx, "")))
	fails("RenameProject", client.RenameProject(ctx, "p", ""))
	fails("DeleteProject", client.DeleteProject(ctx, ""))
	fails("ListMembers", second(client.ListMembers(ctx, "")))
	fails("InviteMember", client.InviteMember(ctx, "p", "u", ""))
	fails("UpdateMemberRole", client.UpdateMemberRole(ctx, "p", "", MemberRoleOwner))
	fails("RemoveMember", client.RemoveMember(ctx, "p", ""))
	fails("AcceptInvitation", client.AcceptInvitation(ctx, ""))
	fails("DeclineInvitation", client.DeclineInvitation(ctx, ""))
	fails("LeaveProject", client.LeaveProject(ctx, ""))
	fails("CreateUser", second(client.CreateUser(ctx, CreateUserRequest{Username: "u", Password: "p"})))
	fails("GetUser", second(client.GetUser(ctx, "")))
	fails("FindUserByUsername", second(client.FindUserByUsername(ctx, "")))
	fails("UpdatePassword", client.UpdatePassword(ctx, "", "new"))
	fails("ResetPassword", client.ResetPassword(ctx, "u", ""))
	fails("DeactivateUser", client.DeactivateUser(ctx, ""))
	fails("ReactivateUser", client.ReactivateUser(ctx, ""))
	fails("CreateEnvironment", second(client.CreateEnvironment(ctx, "p", CreateEnvironmentRequest{Name: "n"})))
	fails("GetEnvironment", second(client.GetEnvironment(ctx, "p", "")))
	fails("ListEnvironments", second(client.ListEnvironments(ctx, "", ListEnvironmentsRequest{})))
	fails("UpdateEnvironment", client.UpdateEnvironment(ctx, "p", UpdateEnvironmentRequest{}))
	fails("DeleteEnvironment", client.DeleteEnvironment(ctx, "", "e"))
	fails("RegisterInfrastructure", second(client.RegisterInfrastructure(ctx, "p", RegisterInfrastructureRequest{Name: "n", EnvironmentID: "e"})))
	fails("GetInfrastructure", second(client.GetInfrastructure(ctx, "p", "")))
	fails("ListInfrastructures", second(client.ListInfrastructures(ctx, "", ListInfrastructuresRequest{})))
	fails("GetInfrastructureManifest", second(client.GetInfrastructureManifest(ctx, "p", "")))
	fails("DeleteInfrastructure", client.DeleteInfrastructure(ctx, "p", ""))
	fails("CreateProbe without project", second(client.CreateProbe(ctx, "", probe.ProbeSpec)))
	fails("CreateProbe without name", second(client.CreateProbe(ctx, "p", ProbeSpec{HTTP: &HTTPProbe{}})))
	fails("CreateProbe without type", second(client.CreateProbe(ctx, "p", ProbeSpec{Name: "n"})))
	fails("UpdateProbe without project", client.UpdateProbe(ctx, "", probe.ProbeSpec))
	fails("UpdateProbe with two types", client.UpdateProbe(ctx, "p", ProbeSpec{Name: "n", HTTP: &HTTPProbe{}, Command: &CommandProbe{}}))
	fails("GetProbe", second(client.GetProbe(ctx, "p", "")))
	fails("ListProbes", second(client.ListProbes(ctx, "", ListProbesRequest{})))
	fails("DeleteProbe", client.DeleteProbe(ctx, "p", ""))
	fails("GetProbeManifest", second(client.GetProbeManifest(ctx, "p", "n", "")))

	if len(fake.all) != 0 {
		t.Errorf("requests were sent: %+v", fake.all)
	}
}
