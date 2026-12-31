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
	experimentJSON = `{"projectID":"p1","experimentID":"x1","name":"exp","description":"d","tags":["a"],"cronSyntax":"0 0 * * *",
		"experimentManifest":"{}","isRemoved":false,"weightages":[{"faultName":"f","weightage":10}],
		"infra":{"infraID":"i1","name":"infra","environmentID":"e1","isActive":true},
		"recentExperimentRunDetails":[{"experimentRunID":"r1","phase":"Completed","resiliencyScore":50.5,"runSequence":2}],
		"createdAt":"1798671754772","createdBy":{"userID":"","username":"admin","email":""}}`
	runJSON = `{"projectID":"p1","experimentID":"x1","experimentName":"exp","experimentRunID":"r1","notifyID":"n1","phase":"Completed",
		"resiliencyScore":50.5,"runSequence":2,"experimentManifest":"{}","executionData":"{}","totalFaults":15,"faultsPassed":1,"faultsFailed":2,
		"faultsAwaited":3,"faultsStopped":4,"faultsNa":5,"weightages":[],"infra":{"infraID":"i1","name":"infra","environmentID":"e1","isActive":true}}`
	hubJSON = `{"id":"h1","name":"hub","description":"d","tags":["a"],"repoURL":"https://git/x","repoBranch":"main","authType":"TOKEN",
		"isDefault":false,"isAvailable":true,"totalFaults":"53","totalExperiments":"10","lastSyncedAt":"1798671754772","isRemoved":false,
		"createdAt":"1798671754772","createdBy":{"userID":"","username":"admin","email":""}}`
	predefinedJSON    = `[{"experimentName":"e","experimentManifest":"m","experimentCSV":"d"}]`
	imageRegistryJSON = `{"imageRegistryID":"r1","projectID":"p1","createdAt":"1798671754772","updatedAt":null,"isRemoved":false,
		"imageRegistryInfo":{"imageRegistryName":"docker.io","imageRepoName":"litmuschaos","imageRegistryType":"public","secretName":null,"isDefault":true}}`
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
	infrastructureRef = InfrastructureRef{ID: "i1", Name: "infra", EnvironmentID: "e1", IsActive: true}
	runSummary        = ExperimentRunSummary{ID: "r1", Phase: RunPhaseCompleted, ResiliencyScore: 50.5, Sequence: 2}
	experimentRun     = ExperimentRun{
		ExperimentRunSummary: runSummary, ProjectID: "p1", ExperimentID: "x1", ExperimentName: "exp", NotifyID: "n1",
		Infrastructure: infrastructureRef, Weights: []FaultWeight{}, Manifest: "{}", ExecutionData: "{}",
		TotalFaults: 15, FaultsPassed: 1, FaultsFailed: 2, FaultsAwaited: 3, FaultsStopped: 4, FaultsNA: 5,
	}
	experiment = Experiment{
		Audit: environment.Audit, ProjectID: "p1", ID: "x1", Name: "exp", Description: "d", Tags: []string{"a"}, Schedule: "0 0 * * *",
		Manifest: "{}", Weights: []FaultWeight{{Fault: "f", Weight: 10}}, Infrastructure: infrastructureRef, RecentRuns: []ExperimentRunSummary{runSummary},
	}
	hub = Hub{
		Audit: environment.Audit, ID: "h1", Name: "hub", Description: "d", Tags: []string{"a"}, URL: "https://git/x", Branch: "main",
		AuthType: GitAuthTypeToken, IsAvailable: true, Faults: 53, Experiments: 10, SyncedAt: created.CreatedAt,
	}
	hubSpec       = HubSpec{Name: "hub", URL: "https://git/x", Branch: "main"}
	predefined    = PredefinedExperiment{Name: "e", Manifest: "m", Description: "d"}
	gitOpsSpec    = GitOpsSpec{URL: "https://git/x", Branch: "main", GitAuth: GitAuth{Type: GitAuthTypeBasic, Username: "u", Password: "s"}}
	imageRegistry = ImageRegistry{Audit: created, ID: "r1", ProjectID: "p1", Spec: ImageRegistrySpec{
		Name: "docker.io", Repository: "litmuschaos", Type: ImageRegistryTypePublic, IsDefault: true,
	}}
	experimentSpec = ExperimentSpec{InfrastructureID: "i1", Manifest: `{"metadata":{"name":"exp"}}`}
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

// live has the operations that use a WebSocket, which have tests of their own.
var live = map[string]bool{"WatchInfrastructures": true, "GetPodLogs": true, "ListNamespaces": true, "ListKubernetesObjects": true}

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
	"GetProjectRole": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetProjectRole(ctx, "p1") },
		[]string{`{"role":"Owner"}`}, []string{`GET /auth/get_project_role/p1`}, MemberRoleOwner,
	},
	"GetProjectRole of someone who is not a member": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetProjectRole(ctx, "p1") },
		[]string{`{"role":"N/A"}`}, []string{`GET /auth/get_project_role/p1`}, MemberRole(""),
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

	"CreateHub": {
		func(ctx context.Context, c *Client) (any, error) { return c.CreateHub(ctx, "p1", hubSpec) },
		[]string{`{"data":{"addChaosHub":{"id":"h1"}}}`},
		[]string{`addChaosHub {"projectID":"p1","request":{"name":"hub","description":"","repoURL":"https://git/x","repoBranch":"main","authType":"NONE","isPrivate":false,"remoteHub":""}}`},
		"h1",
	},
	"CreateRemoteHub": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.CreateRemoteHub(ctx, "p1", RemoteHubSpec{Name: "hub", Tags: []string{"a"}, URL: "https://x/hub.zip"})
		},
		[]string{`{"data":{"addRemoteChaosHub":{"id":"h1"}}}`},
		[]string{`addRemoteChaosHub {"projectID":"p1","request":{"name":"hub","description":"","tags":["a"],"repoURL":"https://x/hub.zip","remoteHub":""}}`},
		"h1",
	},
	"GetHub": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetHub(ctx, "p1", "h1") },
		[]string{`{"data":{"listChaosHub":[{"id":"default","totalFaults":"0","totalExperiments":"0"},` + hubJSON + `]}}`},
		[]string{`listChaosHub {"projectID":"p1","request":{"chaosHubIDs":["h1"]}}`}, &hub,
	},
	"ListHubs": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.ListHubs(ctx, "p1", ListHubsRequest{Filter: &HubFilter{Name: "h", Tags: []string{"a"}}})
		},
		[]string{`{"data":{"listChaosHub":[` + hubJSON + `]}}`},
		[]string{`listChaosHub {"projectID":"p1","request":{"filter":{"chaosHubName":"h","tags":["a"]}}}`}, []Hub{hub},
	},
	"UpdateHub": {
		action(func(ctx context.Context, c *Client) error {
			spec := hubSpec
			spec.GitAuth = GitAuth{Type: GitAuthTypeToken, Token: "t"}
			return c.UpdateHub(ctx, "p1", "h1", spec)
		}),
		[]string{`{"data":{"updateChaosHub":{"id":"h1"}}}`},
		[]string{`updateChaosHub {"projectID":"p1","request":{"id":"h1","name":"hub","description":"","repoURL":"https://git/x","repoBranch":"main","authType":"TOKEN","token":"t","isPrivate":true,"remoteHub":""}}`},
		nil,
	},
	"SyncHub": {
		action(func(ctx context.Context, c *Client) error { return c.SyncHub(ctx, "p1", "h1") }),
		[]string{`{"data":{"syncChaosHub":"ok"}}`}, []string{`syncChaosHub {"hubID":"h1","projectID":"p1"}`}, nil,
	},
	"DeleteHub": {
		action(func(ctx context.Context, c *Client) error { return c.DeleteHub(ctx, "p1", "h1") }),
		[]string{`{"data":{"deleteChaosHub":true}}`}, []string{`deleteChaosHub {"hubID":"h1","projectID":"p1"}`}, nil,
	},
	"ListFaults": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListFaults(ctx, "p1", "h1") },
		[]string{`{"data":{"listChaosFaults":[{"metadata":{"name":"aws"},"spec":{"displayName":"AWS","categoryDescription":"d",
			"faults":[{"name":"stop","displayName":"","description":"s"}]}}]}}`},
		[]string{`listChaosFaults {"hubID":"h1","projectID":"p1"}`},
		[]FaultCategory{{Name: "aws", DisplayName: "AWS", Description: "d", Faults: []FaultSummary{{Name: "stop", Description: "s"}}}},
	},
	"GetFault": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetFault(ctx, "p1", "h1", "aws", "stop") },
		[]string{`{"data":{"getChaosFault":{"fault":"f","engine":"e","csv":"d"}}}`},
		[]string{`getChaosFault {"projectID":"p1","request":{"category":"aws","experimentName":"stop","hubID":"h1"}}`},
		&Fault{Manifest: "f", Engine: "e", Description: "d"},
	},
	"ListPredefinedExperiments": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListPredefinedExperiments(ctx, "p1", "h1") },
		[]string{`{"data":{"listPredefinedExperiments":` + predefinedJSON + `}}`},
		[]string{`listPredefinedExperiments {"hubID":"h1","projectID":"p1"}`}, []PredefinedExperiment{predefined},
	},
	"GetPredefinedExperiment": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.GetPredefinedExperiment(ctx, "p1", "h1", "e")
		},
		[]string{`{"data":{"getPredefinedExperiment":` + predefinedJSON + `}}`},
		[]string{`getPredefinedExperiment {"hubID":"h1","names":["e"],"projectID":"p1"}`}, &predefined,
	},
	"GenerateSSHKey": {
		func(ctx context.Context, c *Client) (any, error) { return c.GenerateSSHKey(ctx) },
		[]string{`{"data":{"generateSSHKey":{"publicKey":"pub","privateKey":"priv"}}}`},
		[]string{`generateSSHKey null`}, &SSHKey{Public: "pub", Private: "priv"},
	},

	"GetGitOps": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetGitOps(ctx, "p1") },
		[]string{`{"data":{"getGitOpsDetails":{"enabled":true,"repoURL":"https://git/x","branch":"main","authType":"BASIC"}}}`},
		[]string{`getGitOpsDetails {"projectID":"p1"}`},
		&GitOps{Enabled: true, URL: "https://git/x", Branch: "main", AuthType: GitAuthTypeBasic},
	},
	"EnableGitOps": {
		action(func(ctx context.Context, c *Client) error { return c.EnableGitOps(ctx, "p1", gitOpsSpec) }),
		[]string{`{"data":{"enableGitOps":true}}`},
		[]string{`enableGitOps {"configurations":{"repoURL":"https://git/x","branch":"main","authType":"BASIC","userName":"u","password":"s"},"projectID":"p1"}`}, nil,
	},
	"UpdateGitOps": {
		action(func(ctx context.Context, c *Client) error { return c.UpdateGitOps(ctx, "p1", gitOpsSpec) }),
		[]string{`{"data":{"updateGitOps":true}}`},
		[]string{`updateGitOps {"configurations":{"repoURL":"https://git/x","branch":"main","authType":"BASIC","userName":"u","password":"s"},"projectID":"p1"}`}, nil,
	},
	"DisableGitOps": {
		action(func(ctx context.Context, c *Client) error { return c.DisableGitOps(ctx, "p1") }),
		[]string{`{"data":{"disableGitOps":true}}`}, []string{`disableGitOps {"projectID":"p1"}`}, nil,
	},
	"GetImageRegistry": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetImageRegistry(ctx, "p1") },
		[]string{`{"data":{"getImageRegistry":` + imageRegistryJSON + `}}`}, []string{`getImageRegistry {"projectID":"p1"}`}, &imageRegistry,
	},
	"UpdateImageRegistry": {
		action(func(ctx context.Context, c *Client) error {
			return c.UpdateImageRegistry(ctx, "p1", ImageRegistrySpec{Name: "r", Repository: "o", Type: ImageRegistryTypePrivate, SecretName: "s", SecretNamespace: "n"})
		}),
		[]string{`{"data":{"getImageRegistry":` + imageRegistryJSON + `}}`, `{"data":{"updateImageRegistry":{"imageRegistryID":"r1"}}}`},
		[]string{
			`getImageRegistry {"projectID":"p1"}`,
			`updateImageRegistry {"id":"r1","info":{"imageRegistryName":"r","imageRepoName":"o","imageRegistryType":"private","secretName":"s","secretNamespace":"n","isDefault":false,"enableRegistry":true},"projectID":"p1"}`,
		}, nil,
	},

	"CreateAPIToken": {
		func(ctx context.Context, c *Client) (any, error) { return c.CreateAPIToken(ctx, "ci", 1) },
		[]string{`{"accessToken":"t","type":"Bearer"}`},
		[]string{`POST /auth/create_token {"days_until_expiration":1,"name":"ci","user_id":"u1"}`}, "t",
	},
	"ListAPITokens": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListAPITokens(ctx) },
		[]string{`{"apiTokens":[{"user_id":"u1","name":"ci","token":"t","expires_at":1798762474,"created_at":1798671754772}]}`},
		[]string{`GET /auth/token/u1`},
		[]APIToken{{Name: "ci", Token: "t", CreatedAt: created.CreatedAt, ExpiresAt: Time{time.Unix(1798762474, 0)}}},
	},
	"DeleteAPIToken": {
		action(func(ctx context.Context, c *Client) error { return c.DeleteAPIToken(ctx, "t") }),
		[]string{done}, []string{`POST /auth/remove_token {"token":"t","userID":"u1"}`}, nil,
	},
	"Logout": {
		action(func(ctx context.Context, c *Client) error { return c.Logout(ctx) }),
		[]string{done}, []string{`POST /auth/logout`}, nil,
	},
	"ListInvitableUsers": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListInvitableUsers(ctx, "p1") },
		[]string{`{"data":[` + userJSON + `]}`}, []string{`GET /auth/invite_users/p1`}, []User{user},
	},
	"GetProbeHistory": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetProbeHistory(ctx, "p1", "probe") },
		[]string{`{"data":{"getProbeReference":{"name":"probe","totalRuns":2,"recentExecutions":[{"faultName":"f","mode":"SOT","executionHistory":[
			{"mode":"SOT","status":{"verdict":"Passed","description":null},
			"executedByExperiment":{"experimentID":"x1","experimentName":"exp","updatedAt":1798671754772,"updatedBy":{"username":"admin"}}}]}]}}}`},
		[]string{`getProbeReference {"probeName":"probe","projectID":"p1"}`},
		&ProbeHistory{Name: "probe", TotalRuns: 2, Faults: []ProbeFaultHistory{{Fault: "f", Mode: ProbeModeStartOfTest, Executions: []ProbeExecution{{
			Mode: ProbeModeStartOfTest, Status: ProbeStatus{Verdict: ProbeVerdictPassed},
			Experiment: ProbeExperiment{ID: "x1", Name: "exp", UpdatedAt: created.CreatedAt, UpdatedBy: UserRef{Username: "admin"}},
		}}}}},
	},
	"ListProbeResults": {
		func(ctx context.Context, c *Client) (any, error) { return c.ListProbeResults(ctx, "p1", "r1", "f") },
		[]string{`{"data":{"getProbesInExperimentRun":[{"mode":"Edge","status":{"verdict":"Failed","description":"d"},"probe":` + probeJSON + `}]}}`},
		[]string{`getProbesInExperimentRun {"fault":"f","projectID":"p1","runID":"r1"}`},
		[]ProbeResult{{Probe: probe, Mode: ProbeModeEdge, Status: ProbeStatus{Verdict: ProbeVerdictFailed, Description: "d"}}},
	},
	"GetExperimentStats": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetExperimentStats(ctx, "p1") },
		[]string{`{"data":{"getExperimentStats":{"totalExperiments":3,"totalExpCategorizedByResiliencyScore":[{"id":40,"count":2}]}}}`}, []string{`getExperimentStats {"projectID":"p1"}`},
		&ExperimentStats{Total: 3, ByResiliencyScore: []ResiliencyScoreBucket{{From: 40, Count: 2}}},
	},
	"GetExperimentRunStats": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetExperimentRunStats(ctx, "p1") },
		[]string{`{"data":{"getExperimentRunStats":{"totalExperimentRuns":21,"totalCompletedExperimentRuns":1,"totalTerminatedExperimentRuns":2,"totalRunningExperimentRuns":3,"totalStoppedExperimentRuns":4,"totalErroredExperimentRuns":5}}}`}, []string{`getExperimentRunStats {"projectID":"p1"}`},
		&ExperimentRunStats{Total: 21, Completed: 1, Terminated: 2, Running: 3, Stopped: 4, Errored: 5},
	},
	"GetInfrastructureStats": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetInfrastructureStats(ctx, "p1") },
		[]string{`{"data":{"getInfraStats":{"totalInfrastructures":10,"totalActiveInfrastructure":1,"totalInactiveInfrastructures":9,"totalConfirmedInfrastructure":3,"totalNonConfirmedInfrastructures":7}}}`}, []string{`getInfraStats {"projectID":"p1"}`},
		&InfrastructureStats{Total: 10, Active: 1, Inactive: 9, Confirmed: 3, Unconfirmed: 7},
	},
	"GetAgentVersions": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetAgentVersions(ctx, "p1") },
		[]string{`{"data":{"getVersionDetails":{"latestVersion":"3.33.0","compatibleVersions":["3.32.0","3.33.0"]}}}`}, []string{`getVersionDetails {"projectID":"p1"}`},
		&AgentVersions{Latest: "3.33.0", Compatible: []string{"3.32.0", "3.33.0"}},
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

	"CreateExperiment": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.CreateExperiment(ctx, "p1", experimentSpec)
		},
		[]string{`{"data":{"createChaosExperiment":{"experimentID":"x1"}}}`},
		[]string{`createChaosExperiment {"projectID":"p1","request":{"infraID":"i1","experimentName":"exp","experimentDescription":"",` +
			`"experimentManifest":"{\"metadata\":{\"name\":\"exp\"}}","cronSyntax":"","weightages":[],"isCustomExperiment":true}}`},
		"x1",
	},
	"UpdateExperiment": {
		action(func(ctx context.Context, c *Client) error {
			return c.UpdateExperiment(ctx, "p1", "x1", ExperimentSpec{
				InfrastructureID: "i1", Description: "d", Tags: []string{"a"}, Manifest: experimentSpec.Manifest,
			})
		}),
		[]string{`{"data":{"updateChaosExperiment":{"experimentID":"x1"}}}`},
		[]string{`updateChaosExperiment {"projectID":"p1","request":{"experimentID":"x1","infraID":"i1","experimentName":"exp","experimentDescription":"d",` +
			`"tags":["a"],"experimentManifest":"{\"metadata\":{\"name\":\"exp\"}}","cronSyntax":"","weightages":[],"isCustomExperiment":true}}`},
		nil,
	},
	"GetExperiment": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetExperiment(ctx, "p1", "x1") },
		[]string{`{"data":{"getExperiment":{"experimentDetails":` + experimentJSON + `}}}`},
		[]string{`getExperiment {"experimentID":"x1","projectID":"p1"}`}, &experiment,
	},
	"ListExperiments": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.ListExperiments(ctx, "p1", ListExperimentsRequest{
				IDs: []string{"x1"}, Pagination: &Pagination{Limit: 1},
				Filter: &ExperimentFilter{Name: "e", InfrastructureID: "i1", InfrastructureActive: new(false), ScheduleType: ScheduleTypeCron},
			})
		},
		[]string{`{"data":{"listExperiment":{"totalNoOfExperiments":3,"experiments":[` + experimentJSON + `]}}}`},
		[]string{`listExperiment {"projectID":"p1","request":{"experimentIDs":["x1"],"pagination":{"page":0,"limit":1},` +
			`"filter":{"experimentName":"e","infraID":"i1","infraActive":false,"scheduleType":"CRON"}}}`},
		&ExperimentList{Experiments: []Experiment{experiment}, Total: 3},
	},
	"RunExperiment": {
		func(ctx context.Context, c *Client) (any, error) { return c.RunExperiment(ctx, "p1", "x1") },
		[]string{`{"data":{"runChaosExperiment":{"notifyID":"n1"}}}`}, []string{`runChaosExperiment {"experimentID":"x1","projectID":"p1"}`}, "n1",
	},
	"SetExperimentScheduleEnabled": {
		action(func(ctx context.Context, c *Client) error {
			return c.SetExperimentScheduleEnabled(ctx, "p1", "x1", false)
		}),
		[]string{`{"data":{"getExperiment":{"experimentDetails":` + experimentJSON + `}}}`, `{"data":{"updateCronExperimentState":true}}`},
		[]string{`getExperiment {"experimentID":"x1","projectID":"p1"}`, `updateCronExperimentState {"disable":true,"experimentID":"x1","projectID":"p1"}`}, nil,
	},
	"DeleteExperiment": {
		action(func(ctx context.Context, c *Client) error { return c.DeleteExperiment(ctx, "p1", "x1") }),
		[]string{`{"data":{"deleteChaosExperiment":true}}`}, []string{`deleteChaosExperiment {"experimentID":"x1","projectID":"p1"}`}, nil,
	},
	"GetExperimentRun": {
		func(ctx context.Context, c *Client) (any, error) { return c.GetExperimentRun(ctx, "p1", "r1") },
		[]string{`{"data":{"getExperimentRun":` + runJSON + `}}`}, []string{`getExperimentRun {"projectID":"p1","runID":"r1"}`}, &experimentRun,
	},
	"FindExperimentRunByNotifyID": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.FindExperimentRunByNotifyID(ctx, "p1", "n1")
		},
		[]string{`{"data":{"getExperimentRun":` + runJSON + `}}`}, []string{`getExperimentRun {"notifyID":"n1","projectID":"p1"}`}, &experimentRun,
	},
	"ListExperimentRuns": {
		func(ctx context.Context, c *Client) (any, error) {
			return c.ListExperimentRuns(ctx, "p1", ListExperimentRunsRequest{
				IDs: []string{"r1"}, ExperimentIDs: []string{"x1"},
				Filter: &ExperimentRunFilter{ExperimentName: "e", InfrastructureID: "i1", Phases: []RunPhase{RunPhaseError}},
			})
		},
		[]string{`{"data":{"listExperimentRun":{"totalNoOfExperimentRuns":3,"experimentRuns":[` + runJSON + `]}}}`},
		[]string{`listExperimentRun {"projectID":"p1","request":{"experimentRunIDs":["r1"],"experimentIDs":["x1"],` +
			`"filter":{"experimentName":"e","infraID":"i1","experimentRunStatus":["Error"]}}}`},
		&ExperimentRunList{Runs: []ExperimentRun{experimentRun}, Total: 3},
	},
	"StopExperimentRun": {
		action(func(ctx context.Context, c *Client) error { return c.StopExperimentRun(ctx, "p1", "x1", "r1") }),
		[]string{`{"data":{"stopExperimentRuns":true}}`}, []string{`stopExperimentRuns {"experimentID":"x1","projectID":"p1","runID":"r1"}`}, nil,
	},
	"StopExperimentRuns": {
		action(func(ctx context.Context, c *Client) error { return c.StopExperimentRuns(ctx, "p1", "x1") }),
		[]string{`{"data":{"stopExperimentRuns":true}}`}, []string{`stopExperimentRuns {"experimentID":"x1","projectID":"p1"}`}, nil,
	},
	"DeleteExperimentRun": {
		action(func(ctx context.Context, c *Client) error { return c.DeleteExperimentRun(ctx, "p1", "x1", "r1") }),
		[]string{`{"data":{"deleteChaosExperiment":true}}`}, []string{`deleteChaosExperiment {"experimentID":"x1","projectID":"p1","runID":"r1"}`}, nil,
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
		if _, ok := contracts[method.Name]; !ok && !live[method.Name] {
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
				if request.authorization != "Bearer "+token {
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

// second returns the error of a call that also returns a value.
func second(_ any, err error) error { return err }

func TestMissingArguments(t *testing.T) {
	client, fake := serve(t, http.StatusOK, `{}`)
	ctx := t.Context()
	fails := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, ErrMissingArgument) {
			t.Errorf("%s: got %v", name, err)
		}
	}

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
	fails("GetProjectRole", second(client.GetProjectRole(ctx, "")))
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
	fails("CreateHub", second(client.CreateHub(ctx, "p", HubSpec{Name: "n", URL: "u"})))
	for kind, auth := range map[string]GitAuth{
		"token":        {Type: GitAuthTypeToken},
		"SSH":          {Type: GitAuthTypeSSH},
		"basic":        {Type: GitAuthTypeBasic, Username: "u"},
		"basic (user)": {Type: GitAuthTypeBasic, Password: "p"},
	} {
		spec := HubSpec{Name: "n", URL: "u", Branch: "b", GitAuth: auth}
		fails("CreateHub without credentials: "+kind, second(client.CreateHub(ctx, "p", spec)))
		fails("UpdateHub without credentials: "+kind, client.UpdateHub(ctx, "p", "h", spec))
	}
	fails("CreateRemoteHub", second(client.CreateRemoteHub(ctx, "p", RemoteHubSpec{Name: "n"})))
	fails("GetHub", second(client.GetHub(ctx, "p", "")))
	fails("ListHubs", second(client.ListHubs(ctx, "", ListHubsRequest{})))
	fails("UpdateHub", client.UpdateHub(ctx, "p", "", HubSpec{Name: "n", URL: "u"}))
	fails("SyncHub", client.SyncHub(ctx, "p", ""))
	fails("DeleteHub", client.DeleteHub(ctx, "p", ""))
	fails("ListFaults", second(client.ListFaults(ctx, "p", "")))
	fails("GetFault", second(client.GetFault(ctx, "p", "h", "c", "")))
	fails("ListPredefinedExperiments", second(client.ListPredefinedExperiments(ctx, "p", "")))
	fails("GetPredefinedExperiment", second(client.GetPredefinedExperiment(ctx, "p", "h", "")))
	fails("GetGitOps", second(client.GetGitOps(ctx, "")))
	fails("EnableGitOps", client.EnableGitOps(ctx, "p", GitOpsSpec{URL: "u", Branch: "b"}))
	fails("UpdateGitOps", client.UpdateGitOps(ctx, "p", GitOpsSpec{URL: "u", Branch: "b", GitAuth: GitAuth{Type: GitAuthTypeToken}}))
	fails("DisableGitOps", client.DisableGitOps(ctx, ""))
	fails("GetImageRegistry", second(client.GetImageRegistry(ctx, "")))
	fails("UpdateImageRegistry", client.UpdateImageRegistry(ctx, "p", ImageRegistrySpec{Name: "n", Repository: "r"}))
	fails("CreateAPIToken", second(client.CreateAPIToken(ctx, "", 1)))
	fails("DeleteAPIToken", client.DeleteAPIToken(ctx, ""))
	fails("ListInvitableUsers", second(client.ListInvitableUsers(ctx, "")))
	fails("GetProbeHistory", second(client.GetProbeHistory(ctx, "p", "")))
	fails("ListProbeResults", second(client.ListProbeResults(ctx, "p", "r", "")))
	fails("GetExperimentStats", second(client.GetExperimentStats(ctx, "")))
	fails("GetExperimentRunStats", second(client.GetExperimentRunStats(ctx, "")))
	fails("GetInfrastructureStats", second(client.GetInfrastructureStats(ctx, "")))
	fails("GetAgentVersions", second(client.GetAgentVersions(ctx, "")))
	for _, err := range client.WatchInfrastructures(ctx, "") {
		fails("WatchInfrastructures", err)
	}
	fails("GetPodLogs", second(client.GetPodLogs(ctx, PodLogsRequest{InfrastructureID: "i", RunID: "r", Pod: "p"})))
	fails("ListNamespaces", second(client.ListNamespaces(ctx, "")))
	fails("ListKubernetesObjects", second(client.ListKubernetesObjects(ctx, "i", "n", KubernetesResource{Version: "v1"})))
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
	fails("CreateExperiment", second(client.CreateExperiment(ctx, "p", ExperimentSpec{InfrastructureID: "i"})))
	fails("CreateExperiment without name", second(client.CreateExperiment(ctx, "p", ExperimentSpec{InfrastructureID: "i", Manifest: "{}"})))
	fails("UpdateExperiment", client.UpdateExperiment(ctx, "p", "", experimentSpec))
	fails("GetExperiment", second(client.GetExperiment(ctx, "p", "")))
	fails("ListExperiments", second(client.ListExperiments(ctx, "", ListExperimentsRequest{})))
	fails("RunExperiment", second(client.RunExperiment(ctx, "p", "")))
	fails("SetExperimentScheduleEnabled", client.SetExperimentScheduleEnabled(ctx, "p", "", true))
	fails("DeleteExperiment", client.DeleteExperiment(ctx, "p", ""))
	fails("GetExperimentRun", second(client.GetExperimentRun(ctx, "p", "")))
	fails("FindExperimentRunByNotifyID", second(client.FindExperimentRunByNotifyID(ctx, "p", "")))
	fails("ListExperimentRuns", second(client.ListExperimentRuns(ctx, "", ListExperimentRunsRequest{})))
	fails("StopExperimentRun", client.StopExperimentRun(ctx, "p", "x", ""))
	fails("StopExperimentRuns", client.StopExperimentRuns(ctx, "p", ""))
	fails("DeleteExperimentRun", client.DeleteExperimentRun(ctx, "p", "x", ""))

	if len(fake.all) != 0 {
		t.Errorf("requests were sent: %+v", fake.all)
	}
}
