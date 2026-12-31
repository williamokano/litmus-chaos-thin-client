//go:build integration

package litmus

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"testing"
	"time"
)

// agent stands in for the agent that Litmus installs in a cluster: it connects to the
// control plane the same way, but only reports what tests ask for. Its protocol comes
// from chaoscenter/subscriber in the Litmus repository.
type agent struct {
	t        *testing.T
	client   *Client
	identity map[string]string
	actions  chan agentAction
}

type agentAction struct {
	Type      string `json:"requestType"`
	RequestID string `json:"requestID"`
	Manifest  string `json:"k8sManifest"`
	Data      string `json:"externalData"`
}

// setting returns the first value with a name in a YAML document.
func setting(t *testing.T, document, name string) string {
	t.Helper()
	match := regexp.MustCompile(`(?m)^\s*` + name + `: "?([^"\s]+)`).FindStringSubmatch(document)
	if match == nil {
		t.Fatalf("no %s in %s", name, document)
	}
	return match[1]
}

// connectAgent makes an infrastructure active, until the test ends.
func connectAgent(t *testing.T, c *Client, projectID string, registration *InfrastructureRegistration) *agent {
	t.Helper()
	a := &agent{t: t, client: c, actions: make(chan agentAction, 10), identity: map[string]string{
		"infraID": registration.ID, "accessKey": setting(t, registration.Manifest, "ACCESS_KEY"), "version": setting(t, registration.Manifest, "VERSION"),
	}}
	confirmation, err := c.graphql[struct {
		AccessKey string `json:"newAccessKey"`
	}](t.Context(), "confirmInfraRegistration", `mutation ($request: InfraIdentity!) {
		confirmInfraRegistration(request: $request) { newAccessKey }
	}`, map[string]any{"request": a.identity})
	must(t, err)
	a.identity["accessKey"] = confirmation.AccessKey

	go func() {
		// It ends with the test, which closes the connection.
		for message, err := range c.subscribe[struct {
			Action agentAction `json:"action"`
		}](t.Context(), "infraConnect", `subscription ($request: InfraIdentity!) {
			infraConnect(request: $request) { action { requestType requestID k8sManifest externalData } }
		}`, map[string]any{"request": a.identity}) {
			if err != nil {
				return
			}
			a.actions <- message.Action
		}
	}()

	for range 100 {
		infrastructure, err := c.GetInfrastructure(t.Context(), projectID, registration.ID)
		must(t, err)
		if infrastructure.IsActive {
			return a
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the infrastructure did not become active")
	return nil
}

// next returns the manifest that comes with the next action.
func (a *agent) next(action string) string {
	a.t.Helper()
	return a.receive(action).Manifest
}

// answer replies to a request for something in the cluster.
func (a *agent) answer(action, mutation, input string, reply map[string]any) {
	request := a.receive(action)
	reply["requestID"], reply["infraID"] = request.RequestID, a.identity
	if _, err := a.client.graphql[string](a.t.Context(), mutation, `mutation ($request: `+input+`!) {
		`+mutation+`(request: $request)
	}`, map[string]any{"request": reply}); err != nil {
		a.t.Error(err)
	}
}

func (a *agent) receive(action string) agentAction {
	a.t.Helper()
	select {
	case got := <-a.actions:
		if got.Type != action {
			a.t.Fatalf("agent received %q, want %q", got.Type, action)
		}
		return got
	case <-time.After(10 * time.Second):
		a.t.Fatalf("agent did not receive %q", action)
		return agentAction{}
	}
}

// report tells the control plane how the run of a manifest goes.
func (a *agent) report(manifest, runID string, phase RunPhase, nodes map[string]any) {
	a.t.Helper()
	experimentID, revisionID, name := setting(a.t, manifest, "workflow_id"), setting(a.t, manifest, "revision_id"), setting(a.t, manifest, "name")
	data, err := json.Marshal(map[string]any{
		"experimentID": experimentID, "revisionID": revisionID, "name": name, "phase": phase, "nodes": nodes,
	})
	must(a.t, err)
	_, err = a.client.graphql[string](a.t.Context(), "chaosExperimentRun", `mutation ($request: ExperimentRunRequest!) {
		chaosExperimentRun(request: $request)
	}`, map[string]any{"request": map[string]any{
		"experimentID": experimentID, "notifyID": setting(a.t, manifest, "notify_id"), "revisionID": revisionID,
		"experimentRunID": runID, "experimentName": name, "infraID": a.identity,
		"executionData": base64.StdEncoding.EncodeToString(data), "completed": phase == RunPhaseCompleted,
		"updatedBy": base64.RawURLEncoding.EncodeToString([]byte("admin")),
	}})
	must(a.t, err)
}
