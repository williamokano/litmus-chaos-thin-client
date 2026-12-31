package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// describe sums up a request: the operation and the variables of a GraphQL document, or
// the method, path and body of any other request.
func describe(method, path string, body []byte) string {
	var document struct {
		Query     string          `json:"query"`
		Variables json.RawMessage `json:"variables"`
	}
	if json.Unmarshal(body, &document) == nil && document.Query != "" {
		_, selection, _ := strings.Cut(document.Query, "{")
		operation := regexp.MustCompile(`\w+`).FindString(selection)
		return operation + " " + string(document.Variables)
	}
	return strings.TrimSpace(method + " " + path + " " + string(body))
}

// execute runs the program against a server that gives a fixed response, and
// returns its output with a description of the requests received.
func execute(t *testing.T, response string, args ...string) (output, request string, err error) {
	t.Helper()
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, describe(r.Method, r.URL.String(), body))
		_, _ = io.WriteString(w, response)
	}))
	defer server.Close()
	t.Setenv("LITMUS_CHAOS_HOST", server.URL)
	// A JWT with the claim {"uid":"u1"}.
	t.Setenv("LITMUS_CHAOS_TOKEN", "e30.eyJ1aWQiOiJ1MSJ9.signature")
	var out strings.Builder
	err = run(t.Context(), args, &out)
	return out.String(), strings.Join(requests, ", then "), err
}

func write(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestCommands(t *testing.T) {
	t.Setenv("LITMUS_CHAOS_PASSWORD", "old")
	t.Setenv("LITMUS_CHAOS_NEW_PASSWORD", "new")
	t.Setenv("LITMUS_CHAOS_GIT_TOKEN", "git-token")
	t.Setenv("LITMUS_CHAOS_GIT_PASSWORD", "git-password")
	t.Setenv("LITMUS_CHAOS_OLD_TOKEN", "old-token")
	const (
		list    = `{"data":[]}`
		tokens  = `{"accessToken":"t","apiTokens":[],"data":[]}`
		results = `{"data":{"getExperimentStats":{},"getExperimentRunStats":{},"getInfraStats":{},"getVersionDetails":{},` +
			`"getProbeReference":{},"getProbesInExperimentRun":[]}}`
		git = `{"data":{"getGitOpsDetails":{},"enableGitOps":true,"updateGitOps":true,"disableGitOps":true,"getImageRegistry":{},"updateImageRegistry":{}}}`
		hub = `{"data":{"listChaosHub":[{"id":"x","totalFaults":"0","totalExperiments":"0"}],"addChaosHub":{"id":"x"},"addRemoteChaosHub":{"id":"x"},` +
			`"updateChaosHub":{},"syncChaosHub":"","deleteChaosHub":true,"listChaosFaults":[],"getChaosFault":{"fault":"f"},` +
			`"listPredefinedExperiments":[],"getPredefinedExperiment":[{}],"generateSSHKey":{}}}`
		data           = `{"data":{"id":"x","projectID":"x"},"userID":"x"}`
		environment    = `{"data":{"getEnvironment":{},"createEnvironment":{},"listEnvironments":{},"updateEnvironment":"","deleteEnvironment":""}}`
		infrastructure = `{"data":{"listInfras":{"infras":[{}]},"registerInfra":{},"getInfraManifest":"---","deleteInfra":"","getServerVersion":{"value":"3"}}}`
		probe          = `{"data":{"listProbes":[{}],"getProbe":{},"getProbeYAML":"{}","addProbe":{},"updateProbe":"","deleteProbe":true}}`
		experiment     = `{"data":{"listExperiment":{},"getExperiment":{"experimentDetails":{"cronSyntax":"* * * * *"}},"createChaosExperiment":{"experimentID":"x"},` +
			`"updateChaosExperiment":{},"runChaosExperiment":{"notifyID":"n"},"updateCronExperimentState":true,"deleteChaosExperiment":true,` +
			`"listExperimentRun":{},"getExperimentRun":{},"stopExperimentRuns":true}}`
	)
	t.Chdir(t.TempDir())
	for name, content := range map[string]string{
		"key":             "key",
		"experiment.json": `{"metadata":{"name":"exp"}}`,
		"probe.json":      `{"name":"n","type":"cmdProbe","createdAt":1,"kubernetesCMDProperties":{"command":"ls"}}`,
	} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Every command gets all the flags it reads, with different values, and the whole
	// request is compared. A flag or an argument in the wrong place cannot go unnoticed.
	for name, test := range map[string]struct {
		response string
		flags    string
		request  string
		silent   bool
	}{
		"list-projects": {
			data, "-name n",
			`GET /auth/list_projects?projectName=n`, false,
		},
		"get-project": {
			data, "-project-id p",
			`GET /auth/get_project/p`, false,
		},
		"create-project": {
			data, "-name n -description d -tag t1 -tag t2",
			`POST /auth/create_project {"projectName":"n","description":"d","tags":["t1","t2"]}`, false,
		},
		"rename-project": {
			data, "-project-id p -name n",
			`POST /auth/update_project_name {"projectID":"p","projectName":"n"}`, true,
		},
		"delete-project": {
			data, "-project-id p",
			`POST /auth/delete_project/p`, true,
		},

		"list-members": {
			list, "-project-id p",
			`GET /auth/get_project_members/p/all`, false,
		},
		"invite-member": {
			data, "-project-id p -user-id u -role Viewer",
			`POST /auth/send_invitation {"projectID":"p","userID":"u","role":"Viewer"}`, true,
		},
		"update-member-role": {
			data, "-project-id p -user-id u -role Owner",
			`POST /auth/update_member_role {"projectID":"p","userID":"u","role":"Owner"}`, true,
		},
		"remove-member": {
			data, "-project-id p -user-id u",
			`POST /auth/remove_invitation {"projectID":"p","userID":"u"}`, true,
		},
		"list-invitations": {
			list, "",
			`GET /auth/list_invitations_with_filters/Pending`, false,
		},
		"accept-invitation": {
			data, "-project-id p",
			`POST /auth/accept_invitation {"projectID":"p"}`, true,
		},
		"decline-invitation": {
			data, "-project-id p",
			`POST /auth/decline_invitation {"projectID":"p"}`, true,
		},
		"get-project-role": {
			`{"role":"Owner"}`, "-project-id p",
			`GET /auth/get_project_role/p`, false,
		},
		"leave-project": {
			`{"role":"Owner"}`, "-project-id p",
			`GET /auth/get_project_role/p, then POST /auth/leave_project {"projectID":"p","role":"Owner"}`, true,
		},
		"list-invitable-users": {
			list, "-project-id p",
			`GET /auth/invite_users/p`, false,
		},

		"list-users": {
			`[]`, "",
			`GET /auth/users`, false,
		},
		"find-user": {
			data, "-username u",
			`GET /auth/get_user_with_project/u, then GET /auth/get_user/x`, false,
		},
		"get-user": {
			data, "-user-id u",
			`GET /auth/get_user/u`, false,
		},
		"create-user": {
			data, "-username u -role user -email e -name n",
			`POST /auth/create_user {"username":"u","password":"new","role":"user","email":"e","name":"n"}`, false,
		},
		"deactivate-user": {
			data, "-username u",
			`POST /auth/update/state {"isDeactivate":true,"username":"u"}`, true,
		},
		"reactivate-user": {
			data, "-username u",
			`POST /auth/update/state {"isDeactivate":false,"username":"u"}`, true,
		},
		"reset-password": {
			data, "-username u",
			`POST /auth/reset/password {"newPassword":"new","username":"u"}`, true,
		},
		"update-password": {
			data, "",
			`POST /auth/update/password {"newPassword":"new","oldPassword":"old"}`, true,
		},
		"update-profile": {
			data, "-email e -name n",
			`POST /auth/update/details {"email":"e","name":"n"}`, true,
		},

		"list-hubs": {
			hub, "-project-id p -name n -description d -tag t1 -tag t2",
			`listChaosHub {"projectID":"p","request":{"filter":{"chaosHubName":"n","description":"d","tags":["t1","t2"]}}}`, false,
		},
		"get-hub": {
			hub, "-project-id p -hub-id x",
			`listChaosHub {"projectID":"p","request":{"chaosHubIDs":["x"]}}`, false,
		},
		"create-hub": {
			hub, "-project-id p -name n -description d -tag t1 -tag t2 -url u -branch b -auth TOKEN",
			`addChaosHub {"projectID":"p","request":{"name":"n","description":"d","tags":["t1","t2"],"repoURL":"u","repoBranch":"b","authType":"TOKEN","token":"git-token","isPrivate":true,"remoteHub":""}}`, false,
		},
		"create-remote-hub": {
			hub, "-project-id p -name n -description d -tag t1 -tag t2 -url u",
			`addRemoteChaosHub {"projectID":"p","request":{"name":"n","description":"d","tags":["t1","t2"],"repoURL":"u","remoteHub":""}}`, false,
		},
		"update-hub": {
			hub, "-project-id p -hub-id h -name n -description d -tag t1 -tag t2 -url u -branch b -auth SSH -ssh-key-file key",
			`updateChaosHub {"projectID":"p","request":{"id":"h","name":"n","description":"d","tags":["t1","t2"],"repoURL":"u","repoBranch":"b","authType":"SSH","sshPrivateKey":"key","isPrivate":true,"remoteHub":""}}`, true,
		},
		"sync-hub": {
			hub, "-project-id p -hub-id h",
			`syncChaosHub {"hubID":"h","projectID":"p"}`, true,
		},
		"delete-hub": {
			hub, "-project-id p -hub-id h",
			`deleteChaosHub {"hubID":"h","projectID":"p"}`, true,
		},
		"list-faults": {
			hub, "-project-id p -hub-id h",
			`listChaosFaults {"hubID":"h","projectID":"p"}`, false,
		},
		"get-fault": {
			hub, "-project-id p -hub-id h -category c -name n",
			`getChaosFault {"projectID":"p","request":{"category":"c","experimentName":"n","hubID":"h"}}`, false,
		},
		"list-predefined-experiments": {
			hub, "-project-id p -hub-id h",
			`listPredefinedExperiments {"hubID":"h","projectID":"p"}`, false,
		},
		"get-predefined-experiment": {
			hub, "-project-id p -hub-id h -name n",
			`getPredefinedExperiment {"hubID":"h","names":["n"],"projectID":"p"}`, false,
		},
		"generate-ssh-key": {
			hub, "",
			`generateSSHKey null`, false,
		},

		"get-gitops": {
			git, "-project-id p",
			`getGitOpsDetails {"projectID":"p"}`, false,
		},
		"enable-gitops": {
			git, "-project-id p -url u -branch b -auth BASIC -username me",
			`enableGitOps {"configurations":{"repoURL":"u","branch":"b","authType":"BASIC","userName":"me","password":"git-password"},"projectID":"p"}`, true,
		},
		"update-gitops": {
			git, "-project-id p -url u -branch b -auth BASIC -username me",
			`updateGitOps {"configurations":{"repoURL":"u","branch":"b","authType":"BASIC","userName":"me","password":"git-password"},"projectID":"p"}`, true,
		},
		"disable-gitops": {
			git, "-project-id p",
			`disableGitOps {"projectID":"p"}`, true,
		},

		"get-image-registry": {
			git, "-project-id p",
			`getImageRegistry {"projectID":"p"}`, false,
		},
		"update-image-registry": {
			git, "-project-id p -name n -repository r -type private -secret s -namespace ns",
			`getImageRegistry {"projectID":"p"}, then updateImageRegistry {"id":"","info":{"imageRegistryName":"n","imageRepoName":"r","imageRegistryType":"private","secretName":"s","secretNamespace":"ns","isDefault":false,"enableRegistry":true},"projectID":"p"}`, true,
		},

		"create-token": {
			tokens, "-name n -days 7",
			`POST /auth/create_token {"days_until_expiration":7,"name":"n","user_id":"u1"}`, false,
		},
		"list-tokens": {
			tokens, "",
			`GET /auth/token/u1`, false,
		},
		"delete-token": {
			tokens, "",
			`POST /auth/remove_token {"token":"old-token","userID":"u1"}`, true,
		},
		"logout": {
			tokens, "",
			`POST /auth/logout`, true,
		},

		"get-experiment-stats": {
			results, "-project-id p",
			`getExperimentStats {"projectID":"p"}`, false,
		},
		"get-experiment-run-stats": {
			results, "-project-id p",
			`getExperimentRunStats {"projectID":"p"}`, false,
		},
		"get-infrastructure-stats": {
			results, "-project-id p",
			`getInfraStats {"projectID":"p"}`, false,
		},

		"get-probe-history": {
			results, "-project-id p -name n",
			`getProbeReference {"probeName":"n","projectID":"p"}`, false,
		},
		"list-probe-results": {
			results, "-project-id p -run-id r -fault f",
			`getProbesInExperimentRun {"fault":"f","projectID":"p","runID":"r"}`, false,
		},

		"list-environments": {
			environment, "-project-id p -name n -description d -tag t1 -tag t2 -type PROD",
			`listEnvironments {"projectID":"p","request":{"filter":{"name":"n","description":"d","type":"PROD","tags":["t1","t2"]}}}`, false,
		},
		"get-environment": {
			environment, "-project-id p -environment-id e",
			`getEnvironment {"environmentID":"e","projectID":"p"}`, false,
		},
		"create-environment": {
			environment, "-project-id p -environment-id e -name n -description d -tag t1 -tag t2 -type PROD",
			`createEnvironment {"projectID":"p","request":{"environmentID":"e","name":"n","type":"PROD","description":"d","tags":["t1","t2"]}}`, false,
		},
		"update-environment": {
			environment, "-project-id p -environment-id e -name n -description d -tag t1 -tag t2 -type PROD",
			`updateEnvironment {"projectID":"p","request":{"environmentID":"e","name":"n","type":"PROD","description":"d","tags":["t1","t2"]}}`, true,
		},
		"delete-environment": {
			environment, "-project-id p -environment-id e",
			`deleteEnvironment {"environmentID":"e","projectID":"p"}`, true,
		},

		"list-infrastructures": {
			infrastructure, "-project-id p -name n -description d -tag t1 -tag t2 -scope cluster",
			`listInfras {"projectID":"p","request":{"filter":{"name":"n","description":"d","infraScope":"cluster","tags":["t1","t2"]}}}`, false,
		},
		"get-infrastructure": {
			infrastructure, "-project-id p -infrastructure-id i",
			`listInfras {"projectID":"p","request":{"infraIDs":["i"]}}`, false,
		},
		"register-infrastructure": {
			infrastructure, "-project-id p -environment-id e -name n -description d -tag t1 -tag t2 -scope namespace -namespace ns -service-account sa",
			`registerInfra {"projectID":"p","request":{"name":"n","environmentID":"e","infraScope":"namespace","description":"d","tags":["t1","t2"],"platformName":"Others","infraNamespace":"ns","infraNsExists":false,"serviceAccount":"sa","infraSaExists":false,"skipSsl":false,"infrastructureType":"Kubernetes"}}`, false,
		},
		"get-infrastructure-manifest": {
			infrastructure, "-project-id p -infrastructure-id i",
			`getInfraManifest {"infraID":"i","projectID":"p"}`, false,
		},
		"delete-infrastructure": {
			infrastructure, "-project-id p -infrastructure-id i",
			`deleteInfra {"infraID":"i","projectID":"p"}`, true,
		},
		"get-agent-versions": {
			results, "-project-id p",
			`getVersionDetails {"projectID":"p"}`, false,
		},
		"server-version": {
			infrastructure, "",
			`getServerVersion null`, false,
		},

		"list-probes": {
			probe, "-project-id p -name n -type cmdProbe",
			`listProbes {"filter":{"name":"n","type":["cmdProbe"]},"names":null,"projectID":"p"}`, false,
		},
		"get-probe": {
			probe, "-project-id p -name n",
			`getProbe {"probeName":"n","projectID":"p"}`, false,
		},
		"get-probe-manifest": {
			probe, "-project-id p -name n -mode EOT",
			`getProbeYAML {"projectID":"p","request":{"mode":"EOT","probeName":"n"}}`, false,
		},
		"create-probe": {
			probe, "-project-id p -file probe.json",
			`addProbe {"projectID":"p","request":{"name":"n","description":"","kubernetesCMDProperties":{"probeTimeout":"","interval":"","stopOnFailure":false,"command":"ls","comparator":{"type":"","criteria":"","value":""}},"type":"cmdProbe","infrastructureType":"Kubernetes"}}`, false,
		},
		"update-probe": {
			probe, "-project-id p -file probe.json",
			`updateProbe {"projectID":"p","request":{"name":"n","description":"","kubernetesCMDProperties":{"probeTimeout":"","interval":"","stopOnFailure":false,"command":"ls","comparator":{"type":"","criteria":"","value":""}},"type":"cmdProbe","infrastructureType":"Kubernetes"}}`, true,
		},
		"delete-probe": {
			probe, "-project-id p -name n",
			`deleteProbe {"probeName":"n","projectID":"p"}`, true,
		},

		"list-experiments": {
			experiment, "-project-id p -name n -infrastructure-id i -type CRON",
			`listExperiment {"projectID":"p","request":{"filter":{"experimentName":"n","infraID":"i","scheduleType":"CRON"}}}`, false,
		},
		"get-experiment": {
			experiment, "-project-id p -experiment-id x",
			`getExperiment {"experimentID":"x","projectID":"p"}`, false,
		},
		"create-experiment": {
			experiment, "-project-id p -infrastructure-id i -description d -tag t1 -tag t2 -file experiment.json",
			`createChaosExperiment {"projectID":"p","request":{"infraID":"i","experimentName":"exp","experimentDescription":"d","tags":["t1","t2"],"experimentManifest":"{\"metadata\":{\"name\":\"exp\"}}","cronSyntax":"","weightages":[],"isCustomExperiment":true}}`, false,
		},
		"update-experiment": {
			experiment, "-project-id p -experiment-id x -infrastructure-id i -description d -tag t1 -tag t2 -file experiment.json",
			`updateChaosExperiment {"projectID":"p","request":{"experimentID":"x","infraID":"i","experimentName":"exp","experimentDescription":"d","tags":["t1","t2"],"experimentManifest":"{\"metadata\":{\"name\":\"exp\"}}","cronSyntax":"","weightages":[],"isCustomExperiment":true}}`, true,
		},
		"run-experiment": {
			experiment, "-project-id p -experiment-id x",
			`runChaosExperiment {"experimentID":"x","projectID":"p"}`, false,
		},
		"pause-experiment": {
			experiment, "-project-id p -experiment-id x",
			`getExperiment {"experimentID":"x","projectID":"p"}, then updateCronExperimentState {"disable":true,"experimentID":"x","projectID":"p"}`, true,
		},
		"resume-experiment": {
			experiment, "-project-id p -experiment-id x",
			`getExperiment {"experimentID":"x","projectID":"p"}, then updateCronExperimentState {"disable":false,"experimentID":"x","projectID":"p"}`, true,
		},
		"delete-experiment": {
			experiment, "-project-id p -experiment-id x",
			`deleteChaosExperiment {"experimentID":"x","projectID":"p"}`, true,
		},

		"list-experiment-runs": {
			experiment, "-project-id p -name n -infrastructure-id i -experiment-id x",
			`listExperimentRun {"projectID":"p","request":{"experimentIDs":["x"],"filter":{"experimentName":"n","infraID":"i"}}}`, false,
		},
		"get-experiment-run": {
			experiment, "-project-id p -run-id r",
			`getExperimentRun {"projectID":"p","runID":"r"}`, false,
		},
		"stop-experiment-run": {
			experiment, "-project-id p -experiment-id x -run-id r",
			`stopExperimentRuns {"experimentID":"x","projectID":"p","runID":"r"}`, true,
		},
		"stop-experiment-runs": {
			experiment, "-project-id p -experiment-id x",
			`stopExperimentRuns {"experimentID":"x","projectID":"p"}`, true,
		},
		"delete-experiment-run": {
			experiment, "-project-id p -experiment-id x -run-id r",
			`deleteChaosExperiment {"experimentID":"x","projectID":"p","runID":"r"}`, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			output, request, err := execute(t, test.response, append([]string{name}, strings.Fields(test.flags)...)...)
			if err != nil {
				t.Fatal(err)
			}
			if request != test.request {
				t.Errorf("request = %s\nwant      %s", request, test.request)
			}
			if (output == "") != test.silent {
				t.Errorf("output = %q", output)
			}
		})
		delete(untested, name)
	}
	for name, test := range liveCommands {
		t.Run(name, func(t *testing.T) {
			output, request, err := executeLive(t, test.response, append([]string{name}, strings.Fields(test.flags)...)...)
			if err != nil {
				t.Fatal(err)
			}
			if request != test.request {
				t.Errorf("request = %s\nwant      %s", request, test.request)
			}
			if !strings.Contains(output, test.output) {
				t.Errorf("output = %q", output)
			}
		})
		delete(untested, name)
	}
	for name := range untested {
		t.Errorf("%s is not tested", name)
	}
}

var untested = func() map[string]bool {
	names := map[string]bool{}
	for name := range commands {
		names[name] = true
	}
	return names
}()

func TestTextIsPrintedRaw(t *testing.T) {
	output, _, err := execute(t, `{"data":{"getInfraManifest":"a: \"b\"\n---"}}`,
		"get-infrastructure-manifest", "-project-id", "p", "-infrastructure-id", "i")
	if err != nil || output != "a: \"b\"\n---\n" {
		t.Errorf("output = %q, error = %v", output, err)
	}
	for role, want := range map[string]string{"Owner": "Owner\n", "N/A": "\n"} {
		output, _, err := execute(t, `{"role":"`+role+`"}`, "get-project-role", "-project-id", "p")
		if err != nil || output != want {
			t.Errorf("role %s: output = %q, error = %v", role, output, err)
		}
	}
}

func TestGetExperimentRunByNotifyID(t *testing.T) {
	_, request, err := execute(t, `{"data":{"getExperimentRun":{}}}`, "get-experiment-run", "-project-id", "p", "-notify-id", "n")
	if err != nil || !strings.Contains(request, `"notifyID":"n"`) {
		t.Errorf("request = %s, error = %v", request, err)
	}
}

func TestPublicHubSendsNoSecrets(t *testing.T) {
	t.Setenv("LITMUS_CHAOS_GIT_TOKEN", "git-token")
	t.Setenv("LITMUS_CHAOS_GIT_PASSWORD", "git-password")
	for _, auth := range []string{"", "NONE"} {
		_, request, err := execute(t, `{"data":{"addChaosHub":{"id":"x"}}}`,
			"create-hub", "-project-id", "p", "-name", "n", "-url", "u", "-branch", "b", "-auth", auth)
		if err != nil || !strings.Contains(request, `"authType":"NONE","isPrivate":false`) {
			t.Errorf("-auth %q: request = %s, error = %v", auth, request, err)
		}
	}
}

func TestUpdateEnvironmentSendsOnlyGivenFlags(t *testing.T) {
	for given, want := range map[string]string{
		"-name=":        `{"environmentID":"e","name":""}`,
		"-type=":        `{"environmentID":"e","type":""}`,
		"-description=": `{"environmentID":"e","description":""}`,
	} {
		_, request, err := execute(t, `{"data":{"updateEnvironment":""}}`, "update-environment", "-project-id", "p", "-environment-id", "e", given)
		if err != nil || !strings.Contains(request, `"request":`+want) {
			t.Errorf("%s: request = %s, error = %v", given, request, err)
		}
	}
}

func TestDefaults(t *testing.T) {
	_, request, err := execute(t, `{"accessToken":"t"}`, "create-token", "-name", "n")
	if err != nil || !strings.Contains(request, `"days_until_expiration":30`) {
		t.Errorf("create-token: request = %s, error = %v", request, err)
	}
	_, request, err = executeLive(t, `{"getKubeObject":{"kubeObj":{"namespace":"n","data":[]}}}`,
		"list-kubernetes-objects", "-infrastructure-id", "i", "-namespace", "n", "-resource", "pods")
	if err != nil || !strings.Contains(request, `"version":"v1"`) {
		t.Errorf("list-kubernetes-objects: request = %s, error = %v", request, err)
	}
}

func TestConnection(t *testing.T) {
	var login, authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			body, _ := io.ReadAll(r.Body)
			login = string(body)
			_, _ = io.WriteString(w, `{"accessToken":"session"}`)
			return
		}
		authorization = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `[]`)
	}))
	defer server.Close()

	t.Setenv("LITMUS_CHAOS_USERNAME", "me")
	t.Setenv("LITMUS_CHAOS_PASSWORD", "secret")
	for _, test := range []struct {
		name, hostVariable, tokenVariable string
		flags                             []string
		login, authorization              string
	}{
		{"flags win", "http://localhost:1", "variable", []string{"-host", server.URL, "-token", "flag"}, "", "Bearer flag"},
		{"variables", server.URL, "variable", nil, "", "Bearer variable"},
		{"password", server.URL, "", nil, `{"password":"secret","username":"me"}`, "Bearer session"},
	} {
		login, authorization = "", ""
		t.Setenv("LITMUS_CHAOS_HOST", test.hostVariable)
		t.Setenv("LITMUS_CHAOS_TOKEN", test.tokenVariable)
		err := run(t.Context(), append([]string{"list-users"}, test.flags...), io.Discard)
		if err != nil || login != test.login || authorization != test.authorization {
			t.Errorf("%s: login = %s, authorization = %q, error = %v", test.name, login, authorization, err)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	for name, args := range map[string][]string{
		"no command":                     nil,
		"unknown command":                {"bogus"},
		"unknown flag":                   {"list-users", "-bogus"},
		"extra argument":                 {"list-users", "extra"},
		"invalid host":                   {"list-users", "-host", "nowhere"},
		"missing argument":               {"get-project"},
		"no SSH key file":                {"create-hub", "-auth", "SSH", "-ssh-key-file", "none"},
		"no SSH key file either":         {"update-hub", "-auth", "SSH", "-ssh-key-file", "none"},
		"no SSH key file for GitOps":     {"enable-gitops", "-auth", "SSH", "-ssh-key-file", "none"},
		"no SSH key file for GitOps (2)": {"update-gitops", "-auth", "SSH", "-ssh-key-file", "none"},
		"no new password":                {"reset-password", "-username", "u"},
		"missing file":                   {"create-probe", "-project-id", "p", "-file", "nowhere"},
		"missing manifest":               {"create-experiment", "-project-id", "p", "-infrastructure-id", "i", "-file", "nowhere"},
		"typo in probe":                  {"update-probe", "-project-id", "p", "-file", write(t, `{"nmae":"n"}`)},
	} {
		if output, request, err := execute(t, `{}`, args...); err == nil || output != "" || request != "" {
			t.Errorf("%s: output = %q, request = %q, error = %v", name, output, request, err)
		}
	}
	if _, _, err := execute(t, `{}`, "list-users", "-help"); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("help: got %v", err)
	}
}

// liveCommands use a WebSocket.
var liveCommands = map[string]struct {
	response string
	flags    string
	request  string
	output   string // a part of it
}{
	"watch-infrastructures": {
		`{"getInfraEvents":{"eventName":"Infra Live"}}`,
		"-project-id p",
		`getInfraEvents {"projectID":"p"}`, `"eventName":"Infra Live"`,
	},
	"list-namespaces": {
		`{"getKubeNamespace":{"kubeNamespace":[{"name":"default"}]}}`,
		"-infrastructure-id i",
		`getKubeNamespace {"request":{"infraID":"i"}}`, `"default"`,
	},
	"list-kubernetes-objects": {
		`{"getKubeObject":{"kubeObj":{"namespace":"litmus","data":[{"name":"web"}]}}}`,
		"-infrastructure-id i -namespace ns -group apps -version v2 -resource deployments",
		`getKubeObject {"request":{"infraID":"i","kubeObjRequest":{"group":"apps","version":"v2","resource":"deployments"},"namespace":"ns","objectType":"kubeobject"}}`, `"web"`,
	},
	"get-pod-logs": {
		`{"getPodLog":{"log":"{\"mainLogs\":\"hello\"}"}}`,
		"-infrastructure-id i -run-id r -pod pod -namespace ns -type ChaosEngine -fault-pod fp -runner-pod rp -fault-namespace fns",
		`getPodLog {"request":{"infraID":"i","experimentRunID":"r","podName":"pod","podNamespace":"ns","podType":"ChaosEngine","expPod":"fp","runnerPod":"rp","chaosNamespace":"fns"}}`, `"hello"`,
	},
}

// indexOf returns the position of v in args, or -1.
func indexOf(args []string, v string) int {
	for i, a := range args {
		if a == v {
			return i
		}
	}
	return -1
}

// executeLive runs a command against a server that answers a subscription with a result.
func executeLive(t *testing.T, response string, args ...string) (output, request string, err error) {
	t.Helper()
	var extraEvents []string
	if i := indexOf(args, "__events__"); i >= 0 {
		extraEvents, args = args[i+1:], args[:i]
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, buffer, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		for range 2 { // the greeting and the subscription
			header := make([]byte, 2)
			_, _ = io.ReadFull(buffer, header)
			size := int(header[1] & 0x7F)
			if size == 126 {
				_, _ = io.ReadFull(buffer, header)
				size = int(header[0])<<8 | int(header[1])
			}
			frame := make([]byte, 4+size) // the mask and the payload
			_, _ = io.ReadFull(buffer, frame)
			for i := range size {
				frame[4+i] ^= frame[i%4]
			}
			var message struct{ Payload json.RawMessage }
			if err := json.Unmarshal(frame[4:], &message); err != nil {
				t.Error(err)
			}
			request = describe("", "", message.Payload)
		}
		var messages []string
		if response != "" {
			messages = append(messages, `{"type":"data","payload":{"data":`+response+`}}`)
		}
		messages = append(messages, extraEvents...)
		messages = append(messages, `{"type":"complete"}`)
		for _, message := range messages {
			_, _ = conn.Write(append([]byte{0x81, 126, byte(len(message) >> 8), byte(len(message))}, message...))
		}
	}))
	defer server.Close()
	t.Setenv("LITMUS_CHAOS_HOST", server.URL)
	t.Setenv("LITMUS_CHAOS_TOKEN", "token")
	var out strings.Builder
	err = run(t.Context(), args, &out)
	return out.String(), request, err
}

func TestWatchPrintsEveryEvent(t *testing.T) {
	data := func(name string) string {
		return `{"type":"data","payload":{"data":{"getInfraEvents":{"eventName":"` + name + `"}}}}`
	}
	output, _, err := executeLive(t, "", "watch-infrastructures", "-project-id", "p", "__events__", data("first"), data("second"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second"} {
		if !strings.Contains(output, `"eventName":"`+name+`"`) {
			t.Errorf("event %q missing from output:\n%s", name, output)
		}
	}
}

func TestWatchStops(t *testing.T) {
	if _, _, err := execute(t, `{"error":"unauthorized"}`, "watch-infrastructures", "-project-id", "p"); err == nil {
		t.Error("a failure was hidden")
	}
	t.Setenv("LITMUS_CHAOS_HOST", "http://localhost:1")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := run(ctx, []string{"watch-infrastructures", "-project-id", "p"}, io.Discard); err != nil {
		t.Errorf("after Ctrl+C: got %v", err)
	}
}
