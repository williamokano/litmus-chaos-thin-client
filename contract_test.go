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
	field, _, _ := strings.Cut(strings.TrimSpace(selection), "(")
	return field + " " + string(body.Variables)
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

	if len(fake.all) != 0 {
		t.Errorf("requests were sent: %+v", fake.all)
	}
}
