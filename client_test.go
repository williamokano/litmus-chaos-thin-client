package litmus

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// request is what the fake server received.
type request struct {
	method, uri, authorization, body string
}

// serve returns a client for a fake server that always gives the same answer,
// and the last request that server received.
func serve(t *testing.T, status int, response string) (*Client, *request) {
	t.Helper()
	got := &request{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*got = request{r.Method, r.RequestURI, r.Header.Get("Authorization"), string(body)}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	client, err := New(t.Context(), server.URL+"/", Credentials{Token: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	return client, got
}

func TestNewRejectsInvalidInput(t *testing.T) {
	for _, host := range []string{"", "litmus.example.com", "ftp://litmus.example.com", "http://", "://"} {
		if _, err := New(t.Context(), host, Credentials{Token: "secret"}); err == nil {
			t.Errorf("host %q: expected an error", host)
		}
	}
	if _, err := New(t.Context(), "http://localhost", Credentials{Username: "admin"}); !errors.Is(err, ErrMissingArgument) {
		t.Errorf("missing password: got %v", err)
	}
}

func TestLogin(t *testing.T) {
	var authorization string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["username"] != "admin" || body["password"] != "litmus" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"invalid_credentials","errorDescription":"Invalid Credentials"}`)
			return
		}
		_, _ = io.WriteString(w, `{"accessToken":"session"}`)
	})
	mux.HandleFunc("GET /auth/users", func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `[]`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client, err := New(t.Context(), server.URL, Credentials{Username: "admin", Password: "litmus"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ListUsers(t.Context()); err != nil {
		t.Fatal(err)
	}
	if authorization != "Bearer session" {
		t.Errorf("authorization = %q", authorization)
	}

	_, err = New(t.Context(), server.URL, Credentials{Username: "admin", Password: "wrong"})
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.Code != "invalid_credentials" {
		t.Errorf("wrong password: got %v", err)
	}
}

// Timestamps are numbers here: decoding them as strings broke every project call.
func TestGetProject(t *testing.T) {
	client, got := serve(t, http.StatusOK, `{"data":{"updatedAt":1798671791080,"createdAt":1798671791080,
		"createdBy":{"userID":"u1","username":"admin","email":""},"projectID":"p1","name":"demo",
		"members":[{"userID":"u1","role":"Owner","invitation":"Accepted","joinedAt":1798671791080}],
		"state":"active","tags":["a"],"description":null}}`)

	project, err := client.GetProject(t.Context(), "a/b")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/auth/get_project/a%2Fb" || got.authorization != "Bearer secret" {
		t.Errorf("request = %+v", got)
	}
	if project.ID != "p1" || project.CreatedBy.Username != "admin" || project.Members[0].Role != MemberRoleOwner {
		t.Errorf("project = %+v", project)
	}
	if !project.CreatedAt.Equal(time.UnixMilli(1798671791080)) {
		t.Errorf("createdAt = %v", project.CreatedAt)
	}
}

func TestListProjects(t *testing.T) {
	client, got := serve(t, http.StatusOK, `{"message":"No projects found"}`)
	list, err := client.ListProjects(t.Context(), ListProjectsRequest{
		Name: "a b", CreatedByMe: new(false), SortBy: ProjectSortByName, Ascending: true, Pagination: &Pagination{Page: 1, Limit: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Projects) != 0 || list.Total != 0 {
		t.Errorf("list = %+v", list)
	}
	want := "/auth/list_projects?createdByMe=false&limit=5&page=1&projectName=a+b&sortAscending=true&sortField=name"
	if got.uri != want {
		t.Errorf("uri = %s", got.uri)
	}
}

func TestLeaveProjectSendsRole(t *testing.T) {
	client, got := serve(t, http.StatusOK, `{"role":"Owner"}`)
	if err := client.LeaveProject(t.Context(), "p1"); err != nil {
		t.Fatal(err)
	}
	if got.uri != "/auth/leave_project" || got.body != `{"projectID":"p1","role":"Owner"}` {
		t.Errorf("request = %+v", got)
	}
}

func TestUpdateEnvironmentOmitsUnsetFields(t *testing.T) {
	for name, test := range map[string]struct {
		request UpdateEnvironmentRequest
		want    string
	}{
		"nothing": {UpdateEnvironmentRequest{ID: "e"}, `{"environmentID":"e"}`},
		"name":    {UpdateEnvironmentRequest{ID: "e", Name: new("n")}, `{"environmentID":"e","name":"n"}`},
		"clear": {
			UpdateEnvironmentRequest{ID: "e", Description: new(""), Tags: []string{}},
			`{"environmentID":"e","description":"","tags":[]}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			client, got := serve(t, http.StatusOK, `{"data":{"updateEnvironment":"ok"}}`)
			if err := client.UpdateEnvironment(t.Context(), "p", test.request); err != nil {
				t.Fatal(err)
			}
			var body struct {
				Variables struct{ Request json.RawMessage }
			}
			if err := json.Unmarshal([]byte(got.body), &body); err != nil {
				t.Fatal(err)
			}
			if string(body.Variables.Request) != test.want {
				t.Errorf("request = %s, want %s", body.Variables.Request, test.want)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	getEnvironment := func(ctx context.Context, c *Client) error {
		_, err := c.GetEnvironment(ctx, "p", "e")
		return err
	}
	getUser := func(ctx context.Context, c *Client) error {
		_, err := c.GetUser(ctx, "u")
		return err
	}
	for name, test := range map[string]struct {
		status   int
		response string
		call     func(context.Context, *Client) error
		want     APIError
		notFound bool
	}{
		"rest": {
			401, `{"error":"unauthorized","errorDescription":"No access"}`, getUser,
			APIError{StatusCode: 401, Code: "unauthorized", Message: "No access"}, false,
		},
		"rest message": {400, `{"message":"already exists"}`, getUser, APIError{StatusCode: 400, Message: "already exists"}, false},
		"rest not found": {
			400, `{"error":"user does not exist","errorDescription":""}`, getUser,
			APIError{StatusCode: 400, Code: "user does not exist"}, true,
		},
		"proxy": {502, `<html>`, getUser, APIError{StatusCode: 502, Message: "Bad Gateway"}, false},
		"graphql not found": {
			200, `{"errors":[{"message":"mongo: no documents in result"}],"data":{"getEnvironment":null}}`, getEnvironment,
			APIError{StatusCode: 200, Message: "mongo: no documents in result"}, true,
		},
		"graphql validation": {422, `{"errors":[{"message":"a"},{"message":"b"}]}`, getEnvironment, APIError{StatusCode: 422, Message: "a; b"}, false},
		"graphql proxy":      {502, `<html>`, getEnvironment, APIError{StatusCode: 502, Message: "Bad Gateway"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := serve(t, test.status, test.response)
			err := test.call(t.Context(), client)
			apiErr, ok := errors.AsType[*APIError](err)
			if !ok || *apiErr != test.want {
				t.Fatalf("got %v, want %v", err, &test.want)
			}
			if errors.Is(err, ErrNotFound) != test.notFound {
				t.Errorf("not found = %v", !test.notFound)
			}
		})
	}

	t.Run("html with status 200", func(t *testing.T) {
		client, _ := serve(t, http.StatusOK, `<html>`)
		if getUser(t.Context(), client) == nil || getEnvironment(t.Context(), client) == nil {
			t.Error("expected an error")
		}
	})
}

func TestMissingArgumentsDoNotReachTheServer(t *testing.T) {
	client, got := serve(t, http.StatusOK, `{}`)
	_, createErr := client.CreateEnvironment(t.Context(), "p", CreateEnvironmentRequest{Type: EnvironmentTypeProd})
	_, getErr := client.GetProject(t.Context(), "")
	for _, err := range []error{createErr, getErr, client.InviteMember(t.Context(), "p", "u", "")} {
		if !errors.Is(err, ErrMissingArgument) {
			t.Errorf("got %v", err)
		}
	}
	if got.uri != "" {
		t.Errorf("unexpected request to %s", got.uri)
	}
}

func TestTime(t *testing.T) {
	for raw, want := range map[string]string{`1798671791080`: `1798671791080`, `"1798671791080"`: `1798671791080`, `0`: `0`, `""`: `0`, `null`: `0`} {
		var value Time
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got, err := json.Marshal(value); err != nil || string(got) != want {
			t.Errorf("%s: got %s, %v", raw, got, err)
		}
	}
	if err := json.Unmarshal([]byte(`"yesterday"`), new(Time)); err == nil || !strings.Contains(err.Error(), "timestamp") {
		t.Errorf("got %v", err)
	}
}

func TestEnvironmentIDFromName(t *testing.T) {
	if got := environmentIDFromName("my-first_env name"); got != "myfirstenv_name" {
		t.Errorf("got %q", got)
	}
}
