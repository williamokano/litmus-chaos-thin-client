package litmus

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// frame builds a WebSocket frame the way servers do, without a mask.
func frame(first byte, payload string) []byte {
	raw := []byte{first}
	switch size := len(payload); {
	case size < 126:
		raw = append(raw, byte(size))
	case size <= 0xFFFF:
		raw = binary.BigEndian.AppendUint16(append(raw, 126), uint16(size))
	default:
		raw = binary.BigEndian.AppendUint64(append(raw, 127), uint64(size))
	}
	return append(raw, payload...)
}

func text(payload string) []byte { return frame(0x81, payload) }

// readFrame reads a frame from a client, which has to be masked.
func readFrame(t *testing.T, reader io.Reader) (byte, string) {
	t.Helper()
	read := func(size uint64) []byte {
		raw := make([]byte, size)
		if _, err := io.ReadFull(reader, raw); err != nil {
			t.Errorf("read frame: %v", err)
		}
		return raw
	}
	header := read(2)
	if header[1]&0x80 == 0 {
		t.Error("the frame has no mask")
	}
	size := uint64(header[1] & 0x7F)
	switch size {
	case 126:
		size = uint64(binary.BigEndian.Uint16(read(2)))
	case 127:
		size = binary.BigEndian.Uint64(read(8))
	}
	mask, payload := read(4), read(size)
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return header[0], string(payload)
}

// serveSocket returns a client for a server that upgrades to a WebSocket, receives a
// subscription, sends some bytes, and then does what after says before closing.
func serveSocket(t *testing.T, sent []byte, after func(io.Reader)) (*Client, *string) {
	t.Helper()
	var subscription string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/query" || r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("Upgrade") != "websocket" ||
			r.Header.Get("Connection") != "Upgrade" || r.Header.Get("Sec-WebSocket-Version") != "13" || len(r.Header.Get("Sec-WebSocket-Key")) != 24 {
			t.Errorf("handshake = %s %v", r.URL, r.Header)
		}
		conn, buffer, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		if first, message := readFrame(t, buffer); first != 0x81 || message != `{"type":"connection_init"}` {
			t.Errorf("first message = %x %s", first, message)
		}
		_, subscription = readFrame(t, buffer)
		_, _ = conn.Write(sent)
		if after != nil {
			after(buffer)
		}
	}))
	t.Cleanup(server.Close)
	client, err := New(t.Context(), server.URL, Credentials{Token: token})
	if err != nil {
		t.Fatal(err)
	}
	return client, &subscription
}

const (
	eventJSON  = `{"eventID":"v1","eventType":"infra-status","eventName":"Infra Live","description":"d","infra":{"infraID":"i1","name":"infra","environmentID":"e1","isActive":true}}`
	eventData  = `{"type":"data","id":"1","payload":{"data":{"getInfraEvents":` + eventJSON + `}}}`
	completion = `{"type":"complete","id":"1"}`
)

var event = InfrastructureEvent{ID: "v1", Type: "infra-status", Name: "Infra Live", Description: "d", Infrastructure: infrastructureRef}

func collect(ctx context.Context, c *Client) ([]InfrastructureEvent, error) {
	var events []InfrastructureEvent
	for event, err := range c.WatchInfrastructures(ctx, "p1") {
		if err != nil {
			return events, err
		}
		events = append(events, event)
	}
	return events, nil
}

func TestWatchInfrastructures(t *testing.T) {
	long := func(size int) string { return strings.Replace(eventData, `"d"`, `"`+strings.Repeat("d", size)+`"`, 1) }
	join := func(frames ...[]byte) []byte {
		var all []byte
		for _, frame := range append(frames, text(completion)) {
			all = append(all, frame...)
		}
		return all
	}
	for name, test := range map[string]struct {
		sent         []byte
		descriptions []int // lengths
	}{
		"no events":     {join(), nil},
		"two events":    {join(text(`{"type":"connection_ack"}`), text(eventData), text(`{"type":"ka"}`), text(eventData)), []int{1, 1}},
		"fragments":     {join(frame(0x01, eventData[:20]), frame(0x00, eventData[20:50]), frame(0x80, eventData[50:])), []int{1}},
		"ping between":  {join(frame(0x01, eventData[:20]), frame(0x89, "are you there"), frame(0x80, eventData[20:])), []int{1}},
		"16-bit length": {join(text(long(60_000))), []int{60_000}},
		"64-bit length": {join(text(long(70_000))), []int{70_000}},
	} {
		t.Run(name, func(t *testing.T) {
			client, subscription := serveSocket(t, test.sent, nil)
			events, err := collect(t.Context(), client)
			if err != nil || len(events) != len(test.descriptions) {
				t.Fatalf("got %d events, %v", len(events), err)
			}
			for i, got := range events {
				want := event
				want.Description = strings.Repeat("d", test.descriptions[i])
				if got != want {
					t.Errorf("event = %.200v", got)
				}
			}
			var sent struct {
				Type, ID string
				Payload  struct {
					Query     string
					Variables map[string]string
				}
			}
			if err := json.Unmarshal([]byte(*subscription), &sent); err != nil {
				t.Fatal(err)
			}
			if sent.Type != "start" || sent.ID == "" || !strings.HasPrefix(sent.Payload.Query, "subscription") ||
				!reflect.DeepEqual(sent.Payload.Variables, map[string]string{"projectID": "p1"}) {
				t.Errorf("subscription = %+v", sent)
			}
		})
	}
}

func TestPingIsAnswered(t *testing.T) {
	answered := make(chan string, 1)
	client, _ := serveSocket(t, append(frame(0x89, "abc"), text(eventData)...), func(reader io.Reader) {
		first, payload := readFrame(t, reader)
		if first != 0x8A {
			t.Errorf("answer = %x", first)
		}
		answered <- payload
	})
	for range client.WatchInfrastructures(t.Context(), "p1") {
		break
	}
	if payload := <-answered; payload != "abc" {
		t.Errorf("answer = %q", payload)
	}
}

func TestSubscriptionErrors(t *testing.T) {
	cut := text(eventData)
	for name, test := range map[string]struct {
		sent []byte
		want string
	}{
		"in the result":       {text(`{"type":"data","payload":{"errors":[{"message":"boom"}]}}`), "boom"},
		"a list":              {text(`{"type":"error","payload":[{"message":"boom"},{"message":"bang"}]}`), "boom; bang"},
		"a single one":        {text(`{"type":"connection_error","payload":{"message":"boom"}}`), "boom"},
		"closed":              {frame(0x88, "\x03\xe8"), "EOF"},
		"dropped":             {nil, "EOF"},
		"cut header":          {cut[:1], "unexpected EOF"},
		"cut length":          {[]byte{0x81, 126, 0}, "unexpected EOF"},
		"cut 64-bit length":   {[]byte{0x81, 127, 0}, "unexpected EOF"},
		"cut payload":         {cut[:len(cut)-1], "unexpected EOF"},
		"absurd length":       {[]byte{0x81, 127, 0x7F, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, "unexpected EOF"},
		"not JSON":            {text("<html>"), "decode getInfraEvents message"},
		"result with no data": {text(`{"type":"data","payload":{"data":null}}`), "no data"},
	} {
		client, _ := serveSocket(t, test.sent, nil)
		events, err := collect(t.Context(), client)
		if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), "watch infrastructures of project p1") || len(events) != 0 {
			t.Errorf("%s: got %v, %v", name, events, err)
		}
	}
}

func TestSubscriptionHandshakeErrors(t *testing.T) {
	client, _ := serve(t, http.StatusUnauthorized, `{"error":"unauthorized"}`)
	_, err := collect(t.Context(), client)
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.StatusCode != http.StatusUnauthorized || apiErr.Code != "unauthorized" {
		t.Errorf("refused: got %v", err)
	}

	client, err = New(t.Context(), "http://127.0.0.1:1", Credentials{Token: token})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collect(t.Context(), client); err == nil {
		t.Error("connected to nothing")
	}

	respond := func(status int, body io.Reader) error {
		client, err := New(t.Context(), "http://localhost", Credentials{Token: token}, WithHTTPClient(&http.Client{
			Transport: roundTripper(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: status, Body: io.NopCloser(body)}, nil
			}),
		}))
		if err != nil {
			t.Fatal(err)
		}
		_, err = collect(t.Context(), client)
		return err
	}
	if err := respond(http.StatusSwitchingProtocols, strings.NewReader("")); err == nil || !strings.Contains(err.Error(), "does not support WebSockets") {
		t.Errorf("read-only connection: got %v", err)
	}
	if err := respond(http.StatusBadGateway, io.MultiReader(strings.NewReader("x"), brokenReader{})); err == nil || !strings.Contains(err.Error(), "read response") {
		t.Errorf("broken response: got %v", err)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("broken") }

func (brokenReader) Write([]byte) (int, error) { return 0, errors.New("broken") }

func (brokenReader) Close() error { return nil }

func TestSubscriptionWriteErrors(t *testing.T) {
	client, err := New(t.Context(), "http://localhost", Credentials{Token: token}, WithHTTPClient(&http.Client{
		Transport: roundTripper(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusSwitchingProtocols, Body: brokenReader{}}, nil
		}),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collect(t.Context(), client); err == nil || !strings.Contains(err.Error(), "broken") {
		t.Errorf("got %v", err)
	}
	// A pong that cannot be sent.
	conn := &socket{brokenReader{}, bufio.NewReader(strings.NewReader(string(frame(0x89, ""))))}
	if _, err := conn.read(); err == nil || err.Error() != "broken" {
		t.Errorf("pong: got %v", err)
	}
	for range client.subscribe[string](t.Context(), "f", "", map[string]any{"x": func() {}}) {
		break
	}
}

func TestWatchingCanBeCanceled(t *testing.T) {
	waiting := func(reader io.Reader) { _, _ = io.Copy(io.Discard, reader) }
	client, _ := serveSocket(t, text(eventData), waiting)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	seen := 0
	for _, err := range client.WatchInfrastructures(ctx, "p1") {
		seen++
		if seen == 1 {
			cancel()
			continue
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	}
	if seen != 2 {
		t.Errorf("%d results", seen)
	}
}

func TestAgentQueries(t *testing.T) {
	logs := PodLogsRequest{InfrastructureID: "i1", RunID: "r1", Pod: "step", Namespace: "n", StepType: "ChaosEngine", FaultPod: "fault", FaultNamespace: "n"}
	getLogs := func(c *Client) (any, error) { return c.GetPodLogs(t.Context(), logs) }
	namespaces := func(c *Client) (any, error) { return c.ListNamespaces(t.Context(), "i1") }
	objects := func(c *Client) (any, error) {
		return c.ListKubernetesObjects(t.Context(), "i1", "default", KubernetesResource{"apps", "v1", "deployments"})
	}
	const logRequest = `{"request":{"infraID":"i1","experimentRunID":"r1","podName":"step","podNamespace":"n","podType":"ChaosEngine","expPod":"fault","chaosNamespace":"n"}}`
	for name, test := range map[string]struct {
		call      func(*Client) (any, error)
		data      string
		variables string
		want      any
		err       string
	}{
		"logs": {
			getLogs, `{"getPodLog":{"log":"{\"mainLogs\":\"a\\\\n\\\\tb\",\"chaosLogs\":{\"fault\":\"c\\\\\\\\d\",\"odd\":\"\\\\x\"}}"}}`, logRequest,
			&PodLogs{Step: "a\n\tb", Fault: map[string]string{"fault": `c\d`, "odd": `\x`}}, "",
		},
		"logs, not connected": {getLogs, `{"getPodLog":{"log":"INFRA ERROR : INFRA NOT CONNECTED"}}`, logRequest, nil, ErrNotConnected.Error()},
		"logs, agent failed":  {getLogs, `{"getPodLog":{"log":"Could not get logs"}}`, logRequest, nil, "Could not get logs"},
		"namespaces": {
			namespaces, `{"getKubeNamespace":{"kubeNamespace":[{"name":"a"},{"name":"b"}]}}`, `{"request":{"infraID":"i1"}}`, []string{"a", "b"}, "",
		},
		"namespaces, not connected": {namespaces, `{"getKubeNamespace":{"kubeNamespace":[]}}`, `{"request":{"infraID":"i1"}}`, nil, ErrNotConnected.Error()},
		"objects": {
			objects, `{"getKubeObject":{"kubeObj":{"namespace":"litmus","data":[{"name":"web","labels":["app=web"]}]}}}`,
			`{"request":{"infraID":"i1","kubeObjRequest":{"group":"apps","version":"v1","resource":"deployments"},"namespace":"default","objectType":"kubeobject"}}`,
			[]KubernetesObject{{"web", []string{"app=web"}}}, "",
		},
		"objects, not connected": {
			objects, `{"getKubeObject":{"kubeObj":{"namespace":"","data":[]}}}`,
			`{"request":{"infraID":"i1","kubeObjRequest":{"group":"apps","version":"v1","resource":"deployments"},"namespace":"default","objectType":"kubeobject"}}`,
			nil, ErrNotConnected.Error(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			client, subscription := serveSocket(t, text(`{"type":"data","payload":{"data":`+test.data+`}}`), nil)
			got, err := test.call(client)
			if test.err != "" {
				if err == nil || !strings.Contains(err.Error(), test.err) {
					t.Errorf("got %v", err)
				}
			} else if err != nil || !reflect.DeepEqual(got, test.want) {
				t.Errorf("got %+v, %v", got, err)
			}
			var sent struct {
				Payload struct{ Variables json.RawMessage }
			}
			if err := json.Unmarshal([]byte(*subscription), &sent); err != nil || string(sent.Payload.Variables) != test.variables {
				t.Errorf("variables = %s, %v", sent.Payload.Variables, err)
			}
		})
	}
}

func TestSilentAgent(t *testing.T) {
	client, _ := serveSocket(t, nil, func(reader io.Reader) { _, _ = io.Copy(io.Discard, reader) })
	client.httpClient.Timeout = 50 * time.Millisecond
	if _, err := client.ListNamespaces(t.Context(), "i1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("no answer: got %v", err)
	}
	client, _ = serveSocket(t, text(completion), nil)
	client.httpClient.Timeout = 0
	if _, err := client.ListNamespaces(t.Context(), "i1"); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Errorf("only a completion: got %v", err)
	}
}

func TestSocketWriteFraming(t *testing.T) {
	// Each size lands in a different length-encoding branch, including the exact boundaries.
	for _, size := range []int{0, 125, 126, 127, 0xFFFF, 0x10000} {
		var buffer bytes.Buffer
		conn := &socket{rwc{&buffer}, bufio.NewReader(&buffer)}
		payload := bytes.Repeat([]byte{0xAB}, size)
		if err := conn.write(opText, payload); err != nil {
			t.Fatal(err)
		}
		raw := buffer.Bytes()
		if raw[0] != 0x80|opText || raw[1]&0x80 == 0 {
			t.Fatalf("size %d: header %x %x", size, raw[0], raw[1])
		}
		indicator := int(raw[1] & 0x7F)
		var mask, body []byte
		switch {
		case size < 126:
			if indicator != size {
				t.Errorf("size %d: indicator %d", size, indicator)
			}
			mask, body = raw[2:6], raw[6:]
		case size <= 0xFFFF:
			if indicator != 126 || int(binary.BigEndian.Uint16(raw[2:4])) != size {
				t.Errorf("size %d: 16-bit length wrong: %x", size, raw[1:4])
			}
			mask, body = raw[4:8], raw[8:]
		default:
			if indicator != 127 || int(binary.BigEndian.Uint64(raw[2:10])) != size {
				t.Errorf("size %d: 64-bit length wrong", size)
			}
			mask, body = raw[10:14], raw[14:]
		}
		if len(body) != size {
			t.Fatalf("size %d: body %d bytes", size, len(body))
		}
		for i := range body {
			if body[i]^mask[i%4] != 0xAB {
				t.Fatalf("size %d: byte %d not masked back", size, i)
			}
		}
	}
}

// rwc turns a buffer into an io.ReadWriteCloser for socket.write.
type rwc struct{ *bytes.Buffer }

func (rwc) Close() error { return nil }
