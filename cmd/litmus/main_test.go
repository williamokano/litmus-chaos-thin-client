package main

import (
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
	t.Setenv("LITMUS_CHAOS_TOKEN", "secret")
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
	const (
		data           = `{"data":{"id":"x","projectID":"x"},"userID":"x"}`
		environment    = `{"data":{"getEnvironment":{},"createEnvironment":{},"listEnvironments":{},"updateEnvironment":"","deleteEnvironment":""}}`
		infrastructure = `{"data":{"listInfras":{"infras":[{}]},"registerInfra":{},"getInfraManifest":"---","deleteInfra":"","getServerVersion":{"value":"3"}}}`
		probe          = `{"data":{"listProbes":[{}],"getProbe":{},"getProbeYAML":"{}","addProbe":{},"updateProbe":"","deleteProbe":true}}`
	)
	probeFile := write(t, `{"name":"n","type":"cmdProbe","createdAt":1,"kubernetesCMDProperties":{"command":"ls"}}`)
	for name, test := range map[string]struct {
		response string
		args     []string
		request  string // a part of it
		silent   bool
	}{
		"list-projects":     {data, []string{"-name", "a"}, "/auth/list_projects", false},
		"get-project":       {data, []string{"-project-id", "p"}, "/auth/get_project/p", false},
		"create-project":    {data, []string{"-name", "a", "-tag", "x", "-tag", "y"}, `"tags":["x","y"]`, false},
		"rename-project":    {data, []string{"-project-id", "p", "-name", "b"}, `"projectName":"b"`, true},
		"delete-project":    {data, []string{"-project-id", "p"}, "/auth/delete_project/p", true},
		"list-members":      {`{"data":[]}`, []string{"-project-id", "p"}, "/auth/get_project_members/p/all", false},
		"list-users":        {`[]`, nil, "/auth/users", false},
		"find-user":         {data, []string{"-username", "u"}, "/auth/get_user/x", false},
		"list-environments": {environment, []string{"-project-id", "p", "-type", "PROD"}, `"filter":{"type":"PROD"}`, false},
		"get-environment":   {environment, []string{"-project-id", "p", "-environment-id", "e"}, `"environmentID":"e"`, false},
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

func TestUsageErrors(t *testing.T) {
	for name, args := range map[string][]string{
		"no command":       nil,
		"unknown command":  {"bogus"},
		"unknown flag":     {"list-users", "-bogus"},
		"extra argument":   {"list-users", "extra"},
		"invalid host":     {"list-users", "-host", "nowhere"},
		"missing argument": {"get-project"},
		"missing file":     {"create-probe", "-project-id", "p", "-file", "nowhere"},
		"typo in probe":    {"update-probe", "-project-id", "p", "-file", write(t, `{"nmae":"n"}`)},
	} {
		if output, request, err := execute(t, `{}`, args...); err == nil || output != "" || request != "" {
			t.Errorf("%s: output = %q, request = %q, error = %v", name, output, request, err)
		}
	}
	if _, _, err := execute(t, `{}`, "list-users", "-help"); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("help: got %v", err)
	}
}
