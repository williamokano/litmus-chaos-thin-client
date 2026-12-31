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
	method, uri, authorization, contentType, body string
}

// token is a JWT with the claim {"uid":"u1"}.
const token = "e30.eyJ1aWQiOiJ1MSJ9.signature"

// fakeServer answers with canned responses and records what it receives.
type fakeServer struct {
	request // the last one
	all     []request
	failAt  int // position, from 1, of a request to answer with a server error
}

// serve returns a client for a fake server that gives the responses in order,
// repeating the last one.
func serve(t *testing.T, status int, responses ...string) (*Client, *fakeServer) {
	t.Helper()
	fake := &fakeServer{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fake.request = request{r.Method, r.RequestURI, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(body)}
		fake.all = append(fake.all, fake.request)
		if len(fake.all) == fake.failAt {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"server_error","errorDescription":"boom"}`)
			return
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, responses[min(len(fake.all), len(responses))-1])
	}))
	t.Cleanup(server.Close)
	client, err := New(t.Context(), server.URL+"/", Credentials{Token: token})
	if err != nil {
		t.Fatal(err)
	}
	return client, fake
}

func TestNewRejectsInvalidInput(t *testing.T) {
	for _, host := range []string{"", "litmus.example.com", "ftp://litmus.example.com", "http://", "://"} {
		if _, err := New(t.Context(), host, Credentials{Token: token}); err == nil {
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

	if client.token != "session" {
		t.Errorf("token = %q", client.token)
	}

	_, err = New(t.Context(), server.URL, Credentials{Username: "admin", Password: "wrong"})
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.Code != "invalid_credentials" {
		t.Errorf("wrong password: got %v", err)
	}
}

func TestLoginWithoutToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	if _, err := New(t.Context(), server.URL, Credentials{Username: "admin", Password: "litmus"}); err == nil {
		t.Error("expected an error")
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
	if got.method != http.MethodGet || got.uri != "/auth/get_project/a%2Fb" || got.authorization != "Bearer "+token {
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
		"project not found": {
			400, `{"error":"project does not exist","errorDescription":"This project does not exist"}`,
			func(ctx context.Context, c *Client) error {
				_, err := c.GetProjectRole(ctx, "p")
				return err
			},
			APIError{StatusCode: 400, Code: "project does not exist", Message: "This project does not exist"}, true,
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

	for _, response := range []string{`<html>`, ``, `{"data":{"getEnvironment":null}}`, `{"data":{}}`, `{"data":{"getEnvironment":[]}}`} {
		t.Run("unusable GraphQL result "+response, func(t *testing.T) {
			client, _ := serve(t, http.StatusOK, response)
			if getEnvironment(t.Context(), client) == nil {
				t.Error("expected an error")
			}
		})
	}
	t.Run("unusable REST result", func(t *testing.T) {
		client, _ := serve(t, http.StatusOK, `<html>`)
		if getUser(t.Context(), client) == nil {
			t.Error("expected an error")
		}
	})
}

func TestAPIErrorText(t *testing.T) {
	for want, err := range map[string]APIError{
		"litmus: unauthorized: No access (status 401)": {StatusCode: 401, Code: "unauthorized", Message: "No access"},
		"litmus: unauthorized (status 401)":            {StatusCode: 401, Code: "unauthorized"},
		"litmus: same (status 400)":                    {StatusCode: 400, Code: "same", Message: "same"},
		"litmus: No access (status 401)":               {StatusCode: 401, Message: "No access"},
	} {
		if err.Error() != want {
			t.Errorf("got %q, want %q", err.Error(), want)
		}
	}
}

func TestOptions(t *testing.T) {
	var path string
	httpClient := &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		path = r.URL.Path
		return nil, io.ErrUnexpectedEOF
	})}
	client, err := New(t.Context(), "http://litmus.invalid/base/", Credentials{Token: "t"}, WithHTTPClient(httpClient), WithGraphQLPath("query"))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteEnvironment(t.Context(), "p", "e"); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("transport error is not wrapped: %v", err)
	}
	if path != "/base/query" {
		t.Errorf("path = %s", path)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCanceledContext(t *testing.T) {
	client, fake := serve(t, http.StatusOK, `[]`)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.ListUsers(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	if len(fake.all) != 0 {
		t.Error("the request was sent")
	}
}

func TestTruncatedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, `[]`)
	}))
	defer server.Close()
	client, err := New(t.Context(), server.URL, Credentials{Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ListUsers(t.Context()); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("got %v", err)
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

func TestGetInfrastructureNotFound(t *testing.T) {
	client, _ := serve(t, http.StatusOK, `{"data":{"listInfras":{"totalNoOfInfras":0,"infras":[]}}}`)
	if _, err := client.GetInfrastructure(t.Context(), "p", "i"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

func TestExperimentManifestMustBeJSON(t *testing.T) {
	client, server := serve(t, http.StatusOK, `{}`)
	_, err := client.CreateExperiment(t.Context(), "p", ExperimentSpec{InfrastructureID: "i", Manifest: "kind: Workflow"})
	if _, ok := errors.AsType[*json.SyntaxError](err); !ok || len(server.all) != 0 {
		t.Errorf("got %v after %d requests", err, len(server.all))
	}
}

func TestPausingWithoutScheduleIsRefused(t *testing.T) {
	client, server := serve(t, http.StatusOK, `{"data":{"getExperiment":{"experimentDetails":{"cronSyntax":""}}}}`)
	if err := client.SetExperimentScheduleEnabled(t.Context(), "p", "x", false); !errors.Is(err, ErrNoSchedule) || len(server.all) != 1 {
		t.Errorf("got %v after %d requests", err, len(server.all))
	}
}

func TestHubContentNotFound(t *testing.T) {
	for name, test := range map[string]struct {
		response string
		call     func(*Client) error
	}{
		"hub": {`{"data":{"listChaosHub":[{"id":"default","totalFaults":"0","totalExperiments":"0"}]}}`, func(c *Client) error {
			_, err := c.GetHub(t.Context(), "p", "h")
			return err
		}},
		"fault": {`{"data":{"getChaosFault":{"fault":"","engine":"","csv":""}}}`, func(c *Client) error {
			_, err := c.GetFault(t.Context(), "p", "h", "c", "f")
			return err
		}},
		"experiment": {`{"data":{"getPredefinedExperiment":[]}}`, func(c *Client) error {
			_, err := c.GetPredefinedExperiment(t.Context(), "p", "h", "e")
			return err
		}},
	} {
		client, _ := serve(t, http.StatusOK, test.response)
		if err := test.call(client); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Taking it for not being a member would let the last owner leave.
func TestAnswerWithoutRole(t *testing.T) {
	for name, call := range map[string]func(*Client) error{
		"GetProjectRole": func(c *Client) error { return second(c.GetProjectRole(t.Context(), "p")) },
		"LeaveProject":   func(c *Client) error { return c.LeaveProject(t.Context(), "p") },
	} {
		client, fake := serve(t, http.StatusOK, `{"data":{"role":"Owner"}}`)
		if err := call(client); err == nil || !strings.Contains(err.Error(), "did not return a role") {
			t.Errorf("%s: got %v", name, err)
		}
		if len(fake.all) != 1 {
			t.Errorf("%s: requests = %+v", name, fake.all)
		}
	}
}

func TestTokenWithoutUser(t *testing.T) {
	for name, token := range map[string]string{
		"not a JWT": "opaque", "not base64": "e30.?.x", "not JSON": "e30.eA.x", "no user": "e30.e30.x", "two parts": "e30.eyJ1aWQiOiJ1MSJ9",
	} {
		client, err := New(t.Context(), "http://localhost:1", Credentials{Token: token})
		if err != nil {
			t.Fatal(err)
		}
		for operation, err := range map[string]error{
			"create": second(client.CreateAPIToken(t.Context(), "n", 1)),
			"list":   second(client.ListAPITokens(t.Context())),
			"delete": client.DeleteAPIToken(t.Context(), "t"),
		} {
			if err == nil || !strings.Contains(err.Error(), "does not tell who the user is") {
				t.Errorf("%s, %s: got %v", name, operation, err)
			}
		}
	}
}

func TestAPITokenNeedsADay(t *testing.T) {
	client, fake := serve(t, http.StatusOK, `{}`)
	if _, err := client.CreateAPIToken(t.Context(), "n", 0); err == nil || len(fake.all) != 0 {
		t.Errorf("got %v after %d requests", err, len(fake.all))
	}
}

func TestAPITokenWithoutExpiration(t *testing.T) {
	client, _ := serve(t, http.StatusOK, `{"apiTokens":[{"name":"n","expires_at":0}]}`)
	tokens, err := client.ListAPITokens(t.Context())
	if err != nil || len(tokens) != 1 || !tokens[0].ExpiresAt.IsZero() {
		t.Errorf("got %+v, %v", tokens, err)
	}
}
