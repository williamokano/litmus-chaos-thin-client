//go:build integration

package litmus

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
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
	conn     io.ReadWriteCloser
	actions  chan agentAction
}

type agentAction struct {
	Type     string `json:"requestType"`
	Manifest string `json:"k8sManifest"`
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

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.baseURL+c.graphQLPath, nil)
	must(t, err)
	for name, value := range map[string]string{
		"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "bGl0bXVzbGl0bXVzMTIzNA==",
	} {
		request.Header.Set(name, value)
	}
	response, err := http.DefaultTransport.RoundTrip(request)
	must(t, err)
	if response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("connect agent: status %d", response.StatusCode)
	}
	a.conn = response.Body.(io.ReadWriteCloser)
	t.Cleanup(func() { _ = a.conn.Close() })
	go a.listen()

	a.write(`{"type":"connection_init"}`)
	payload, err := json.Marshal(map[string]any{"type": "start", "id": "1", "payload": map[string]any{
		"query": `subscription ($request: InfraIdentity!) {
			infraConnect(request: $request) { action { requestType k8sManifest } }
		}`,
		"variables": map[string]any{"request": a.identity},
	}})
	must(t, err)
	a.write(string(payload))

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

// write sends a WebSocket text frame. The protocol wants a mask, and zero is one.
func (a *agent) write(text string) {
	a.t.Helper()
	frame := []byte{0x81, 0x80 | 126, byte(len(text) >> 8), byte(len(text)), 0, 0, 0, 0}
	_, err := a.conn.Write(append(frame, text...))
	must(a.t, err)
}

func (a *agent) listen() {
	reader := bufio.NewReader(a.conn)
	for {
		var header [2]byte
		if _, err := io.ReadFull(reader, header[:]); err != nil {
			return // the test ended
		}
		length := uint64(header[1])
		switch length {
		case 126:
			var size uint16
			_ = binary.Read(reader, binary.BigEndian, &size)
			length = uint64(size)
		case 127:
			_ = binary.Read(reader, binary.BigEndian, &length)
		}
		raw := make([]byte, length)
		if _, err := io.ReadFull(reader, raw); err != nil {
			return
		}
		var message struct {
			Payload struct {
				Data struct {
					InfraConnect struct {
						Action agentAction `json:"action"`
					} `json:"infraConnect"`
				} `json:"data"`
			} `json:"payload"`
		}
		if json.Unmarshal(raw, &message) == nil && message.Payload.Data.InfraConnect.Action.Type != "" {
			a.actions <- message.Payload.Data.InfraConnect.Action
		}
	}
}

// next returns the manifest that comes with the next action.
func (a *agent) next(action string) string {
	a.t.Helper()
	select {
	case got := <-a.actions:
		if got.Type != action {
			a.t.Fatalf("agent received %q, want %q", got.Type, action)
		}
		return got.Manifest
	case <-time.After(10 * time.Second):
		a.t.Fatalf("agent did not receive %q", action)
		return ""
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
