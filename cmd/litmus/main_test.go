package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// execute runs the program against a server that gives a fixed response, and
// returns its output with the last request received.
func execute(t *testing.T, response string, args ...string) (output, request string, err error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request = r.URL.Path + " " + string(body)
		_, _ = io.WriteString(w, response)
	}))
	defer server.Close()
	t.Setenv("LITMUS_CHAOS_HOST", server.URL)
	// A JWT with the claim {"uid":"u1"}.
	t.Setenv("LITMUS_CHAOS_TOKEN", "e30.eyJ1aWQiOiJ1MSJ9.signature")
	var out strings.Builder
	err = run(t.Context(), args, &out)
	return out.String(), request, err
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
	keyFile := write(t, "key")
	manifestFile := write(t, `{"metadata":{"name":"exp"}}`)
	probeFile := write(t, `{"name":"n","type":"cmdProbe","createdAt":1,"kubernetesCMDProperties":{"command":"ls"}}`)
	for name, test := range map[string]struct {
		response string
		args     []string
		request  string // a part of it
		silent   bool
	}{
		"list-projects":               {data, []string{"-name", "a"}, "/auth/list_projects", false},
		"get-project":                 {data, []string{"-project-id", "p"}, "/auth/get_project/p", false},
		"create-project":              {data, []string{"-name", "a", "-tag", "x", "-tag", "y"}, `"tags":["x","y"]`, false},
		"rename-project":              {data, []string{"-project-id", "p", "-name", "b"}, `"projectName":"b"`, true},
		"delete-project":              {data, []string{"-project-id", "p"}, "/auth/delete_project/p", true},
		"list-members":                {`{"data":[]}`, []string{"-project-id", "p"}, "/auth/get_project_members/p/all", false},
		"list-users":                  {`[]`, nil, "/auth/users", false},
		"find-user":                   {data, []string{"-username", "u"}, "/auth/get_user/x", false},
		"invite-member":               {data, []string{"-project-id", "p", "-user-id", "u", "-role", "Viewer"}, `"role":"Viewer"`, true},
		"update-member-role":          {data, []string{"-project-id", "p", "-user-id", "u", "-role", "Owner"}, `"role":"Owner"`, true},
		"remove-member":               {data, []string{"-project-id", "p", "-user-id", "u"}, `"userID":"u"`, true},
		"list-invitations":            {`{"data":[]}`, nil, "/auth/list_invitations", false},
		"accept-invitation":           {data, []string{"-project-id", "p"}, "/auth/accept_invitation", true},
		"decline-invitation":          {data, []string{"-project-id", "p"}, "/auth/decline_invitation", true},
		"leave-project":               {data, []string{"-project-id", "p"}, "/auth/leave_project", true},
		"get-user":                    {data, []string{"-user-id", "u"}, "/auth/get_user/u", false},
		"create-user":                 {data, []string{"-username", "u", "-role", "user", "-email", "e"}, `{"username":"u","password":"new","role":"user","email":"e"}`, false},
		"deactivate-user":             {data, []string{"-username", "u"}, `"isDeactivate":true`, true},
		"reactivate-user":             {data, []string{"-username", "u"}, `"isDeactivate":false`, true},
		"reset-password":              {data, []string{"-username", "u"}, `"newPassword":"new"`, true},
		"update-password":             {data, nil, `"oldPassword":"old"`, true},
		"update-profile":              {data, []string{"-email", "e"}, `{"email":"e"}`, true},
		"list-hubs":                   {hub, []string{"-project-id", "p", "-name", "n"}, `"chaosHubName":"n"`, false},
		"get-hub":                     {hub, []string{"-project-id", "p", "-hub-id", "x"}, `"chaosHubIDs":["x"]`, false},
		"create-hub":                  {hub, []string{"-project-id", "p", "-name", "n", "-url", "u", "-branch", "b", "-auth", "TOKEN"}, `"authType":"TOKEN","token":"git-token"`, false},
		"create-remote-hub":           {hub, []string{"-project-id", "p", "-name", "n", "-url", "u"}, `"repoURL":"u"`, false},
		"update-hub":                  {hub, []string{"-project-id", "p", "-hub-id", "h", "-name", "n", "-url", "u", "-branch", "b", "-auth", "SSH", "-ssh-key-file", keyFile}, `"sshPrivateKey":"key"`, true},
		"sync-hub":                    {hub, []string{"-project-id", "p", "-hub-id", "h"}, `syncChaosHub`, true},
		"delete-hub":                  {hub, []string{"-project-id", "p", "-hub-id", "h"}, `deleteChaosHub`, true},
		"list-faults":                 {hub, []string{"-project-id", "p", "-hub-id", "h"}, `listChaosFaults`, false},
		"get-fault":                   {hub, []string{"-project-id", "p", "-hub-id", "h", "-category", "c", "-name", "f"}, `{"category":"c","experimentName":"f","hubID":"h"}`, false},
		"list-predefined-experiments": {hub, []string{"-project-id", "p", "-hub-id", "h"}, `listPredefinedExperiments`, false},
		"get-predefined-experiment":   {hub, []string{"-project-id", "p", "-hub-id", "h", "-name", "e"}, `"names":["e"]`, false},
		"generate-ssh-key":            {hub, nil, `generateSSHKey`, false},
		"get-gitops":                  {git, []string{"-project-id", "p"}, `getGitOpsDetails`, false},
		"enable-gitops":               {git, []string{"-project-id", "p", "-url", "u", "-branch", "b", "-auth", "BASIC", "-username", "me"}, `"userName":"me","password":"git-password"`, true},
		"update-gitops":               {git, []string{"-project-id", "p", "-url", "u", "-branch", "b", "-auth", "BASIC", "-username", "me"}, `updateGitOps`, true},
		"disable-gitops":              {git, []string{"-project-id", "p"}, `disableGitOps`, true},
		"get-image-registry":          {git, []string{"-project-id", "p"}, `getImageRegistry`, false},
		"update-image-registry":       {git, []string{"-project-id", "p", "-name", "r", "-repository", "o", "-type", "private", "-secret", "s", "-namespace", "n"}, `"imageRegistryName":"r","imageRepoName":"o","imageRegistryType":"private","secretName":"s","secretNamespace":"n"`, true},
		"create-token":                {tokens, []string{"-name", "ci", "-days", "7"}, `"days_until_expiration":7,"name":"ci"`, false},
		"list-tokens":                 {tokens, nil, "/auth/token/u1", false},
		"delete-token":                {tokens, nil, `"token":"old-token"`, true},
		"logout":                      {tokens, nil, "/auth/logout", true},
		"list-invitable-users":        {tokens, []string{"-project-id", "p"}, "/auth/invite_users/p", false},
		"get-experiment-stats":        {results, []string{"-project-id", "p"}, `getExperimentStats`, false},
		"get-experiment-run-stats":    {results, []string{"-project-id", "p"}, `getExperimentRunStats`, false},
		"get-infrastructure-stats":    {results, []string{"-project-id", "p"}, `getInfraStats`, false},
		"get-agent-versions":          {results, []string{"-project-id", "p"}, `getVersionDetails`, false},
		"get-probe-history":           {results, []string{"-project-id", "p", "-name", "n"}, `"probeName":"n"`, false},
		"list-probe-results":          {results, []string{"-project-id", "p", "-run-id", "r", "-fault", "f"}, `{"fault":"f","projectID":"p","runID":"r"}`, false},
		"list-environments":           {environment, []string{"-project-id", "p", "-type", "PROD"}, `"filter":{"type":"PROD"}`, false},
		"get-environment":             {environment, []string{"-project-id", "p", "-environment-id", "e"}, `"environmentID":"e"`, false},
		"create-environment": {
			environment, []string{"-project-id", "p", "-name", "a b", "-type", "PROD"}, `"environmentID":"a_b"`, false,
		},
		// Only the flags that were given may be sent, even when empty.
		"update-environment": {
			environment, []string{"-project-id", "p", "-environment-id", "e", "-description", ""},
			`"request":{"environmentID":"e","description":""}`, true,
		},
		"delete-environment": {environment, []string{"-project-id", "p", "-environment-id", "e"}, "deleteEnvironment", true},

		"list-infrastructures": {infrastructure, []string{"-project-id", "p", "-scope", "cluster"}, `"filter":{"infraScope":"cluster"}`, false},
		"get-infrastructure":   {infrastructure, []string{"-project-id", "p", "-infrastructure-id", "i"}, `"infraIDs":["i"]`, false},
		"register-infrastructure": {
			infrastructure, []string{"-project-id", "p", "-environment-id", "e", "-name", "n", "-scope", "namespace", "-namespace", "ns"},
			`"infraNamespace":"ns"`, false,
		},
		"get-infrastructure-manifest": {infrastructure, []string{"-project-id", "p", "-infrastructure-id", "i"}, `"infraID":"i"`, false},
		"delete-infrastructure":       {infrastructure, []string{"-project-id", "p", "-infrastructure-id", "i"}, "deleteInfra", true},
		"server-version":              {infrastructure, nil, "getServerVersion", false},

		"list-probes":        {probe, []string{"-project-id", "p", "-type", "cmdProbe"}, `"filter":{"type":["cmdProbe"]}`, false},
		"get-probe":          {probe, []string{"-project-id", "p", "-name", "n"}, `"probeName":"n"`, false},
		"get-probe-manifest": {probe, []string{"-project-id", "p", "-name", "n", "-mode", "EOT"}, `"mode":"EOT"`, false},
		"create-probe":       {probe, []string{"-project-id", "p", "-file", probeFile}, `"command":"ls"`, false},
		"update-probe":       {probe, []string{"-project-id", "p", "-file", probeFile}, `"command":"ls"`, true},
		"delete-probe":       {probe, []string{"-project-id", "p", "-name", "n"}, "deleteProbe", true},

		"list-experiments":      {experiment, []string{"-project-id", "p", "-type", "CRON"}, `"filter":{"scheduleType":"CRON"}`, false},
		"get-experiment":        {experiment, []string{"-project-id", "p", "-experiment-id", "x"}, `"experimentID":"x"`, false},
		"create-experiment":     {experiment, []string{"-project-id", "p", "-infrastructure-id", "i", "-file", manifestFile}, `"experimentName":"exp"`, false},
		"update-experiment":     {experiment, []string{"-project-id", "p", "-experiment-id", "x", "-infrastructure-id", "i", "-file", manifestFile}, `"experimentID":"x"`, true},
		"run-experiment":        {experiment, []string{"-project-id", "p", "-experiment-id", "x"}, "runChaosExperiment", false},
		"pause-experiment":      {experiment, []string{"-project-id", "p", "-experiment-id", "x"}, `"disable":true`, true},
		"resume-experiment":     {experiment, []string{"-project-id", "p", "-experiment-id", "x"}, `"disable":false`, true},
		"delete-experiment":     {experiment, []string{"-project-id", "p", "-experiment-id", "x"}, `{"experimentID":"x","projectID":"p"}`, true},
		"list-experiment-runs":  {experiment, []string{"-project-id", "p", "-experiment-id", "x"}, `"experimentIDs":["x"]`, false},
		"get-experiment-run":    {experiment, []string{"-project-id", "p", "-run-id", "r"}, `"runID":"r"`, false},
		"stop-experiment-run":   {experiment, []string{"-project-id", "p", "-experiment-id", "x", "-run-id", "r"}, `"runID":"r"`, true},
		"stop-experiment-runs":  {experiment, []string{"-project-id", "p", "-experiment-id", "x"}, "stopExperimentRuns", true},
		"delete-experiment-run": {experiment, []string{"-project-id", "p", "-experiment-id", "x", "-run-id", "r"}, `"runID":"r"`, true},
	} {
		t.Run(name, func(t *testing.T) {
			output, request, err := execute(t, test.response, append([]string{name}, test.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(request, test.request) {
				t.Errorf("request = %s", request)
			}
			if (output == "") != test.silent {
				t.Errorf("output = %q", output)
			}
		})
		delete(untested, name)
	}
	for name, test := range liveCommands {
		t.Run(name, func(t *testing.T) {
			output, request, err := executeLive(t, test.response, append([]string{name}, test.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(request, test.request) {
				t.Errorf("request = %s", request)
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
}

func TestGetExperimentRunByNotifyID(t *testing.T) {
	_, request, err := execute(t, `{"data":{"getExperimentRun":{}}}`, "get-experiment-run", "-project-id", "p", "-notify-id", "n")
	if err != nil || !strings.Contains(request, `"notifyID":"n"`) {
		t.Errorf("request = %s, error = %v", request, err)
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
	args     []string
	request  string // a part of it
	output   string // a part of it
}{
	"watch-infrastructures": {`{"getInfraEvents":{"eventName":"Infra Live"}}`, []string{"-project-id", "p"}, `"projectID":"p"`, `"eventName":"Infra Live"`},
	"list-namespaces":       {`{"getKubeNamespace":{"kubeNamespace":[{"name":"default"}]}}`, []string{"-infrastructure-id", "i"}, `"infraID":"i"`, `"default"`},
	"list-kubernetes-objects": {
		`{"getKubeObject":{"kubeObj":{"namespace":"litmus","data":[{"name":"web"}]}}}`,
		[]string{"-infrastructure-id", "i", "-namespace", "n", "-group", "apps", "-resource", "deployments"},
		`{"group":"apps","version":"v1","resource":"deployments"}`, `"web"`,
	},
	"get-pod-logs": {
		`{"getPodLog":{"log":"{\"mainLogs\":\"hello\"}"}}`,
		[]string{
			"-infrastructure-id", "i", "-run-id", "r", "-pod", "p", "-namespace", "n", "-type", "ChaosEngine",
			"-fault-pod", "f", "-runner-pod", "u", "-fault-namespace", "m",
		},
		`{"infraID":"i","experimentRunID":"r","podName":"p","podNamespace":"n","podType":"ChaosEngine","expPod":"f","runnerPod":"u","chaosNamespace":"m"}`, `"hello"`,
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
			request = string(frame[4:])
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
