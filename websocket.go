package litmus

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
)

// WebSocket frame types, from RFC 6455.
const (
	opContinuation = 0x0
	opText         = 0x1
	opClose        = 0x8
	opPing         = 0x9
	opPong         = 0xA
)

// socket is the client side of a WebSocket. It has what GraphQL subscriptions need: text
// messages, without extensions. It is not safe for concurrent use, except for Close.
type socket struct {
	io.ReadWriteCloser
	reader *bufio.Reader
}

// dial opens a WebSocket to the GraphQL endpoint.
func (c *Client) dial(ctx context.Context) (*socket, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+c.graphQLPath, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	var key [16]byte
	_, _ = rand.Read(key[:]) // never fails
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString(key[:]))
	req.Header.Set("Sec-WebSocket-Protocol", "graphql-ws")
	req.Header.Set("Authorization", "Bearer "+c.token)

	// The timeout of an HTTP client includes reading the body, which here is the whole
	// conversation.
	httpClient := *c.httpClient
	httpClient.Timeout = 0
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		defer func() { _ = res.Body.Close() }()
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			return nil, fmt.Errorf("read response: %w", err)
		}
		return nil, newRESTError(res.StatusCode, raw)
	}
	conn, ok := res.Body.(io.ReadWriteCloser)
	if !ok {
		_ = res.Body.Close()
		return nil, errors.New("the HTTP client does not support WebSockets")
	}
	return &socket{conn, bufio.NewReader(conn)}, nil
}

// write sends a frame.
func (s *socket) write(opcode byte, payload []byte) error {
	const final, masked = 0x80, 0x80
	frame := []byte{final | opcode}
	switch size := len(payload); {
	case size < 126:
		frame = append(frame, masked|byte(size))
	case size <= 0xFFFF:
		frame = binary.BigEndian.AppendUint16(append(frame, masked|126), uint16(size))
	default:
		frame = binary.BigEndian.AppendUint64(append(frame, masked|127), uint64(size))
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:]) // never fails
	frame = append(frame, mask[:]...)
	for i, b := range payload {
		frame = append(frame, b^mask[i%4])
	}
	_, err := s.Write(frame)
	return err
}

// read returns the next text message, answering the pings that come before it.
func (s *socket) read() ([]byte, error) {
	var message []byte
	for {
		var header [2]byte
		if _, err := io.ReadFull(s.reader, header[:]); err != nil {
			return nil, err
		}
		final, opcode := header[0]&0x80 != 0, header[0]&0x0F
		size := int64(header[1] & 0x7F)
		switch size {
		case 126:
			var long uint16
			if err := binary.Read(s.reader, binary.BigEndian, &long); err != nil {
				return nil, err
			}
			size = int64(long)
		case 127:
			if err := binary.Read(s.reader, binary.BigEndian, &size); err != nil {
				return nil, err
			}
		}
		// Unlike allocating the announced size, this only takes what really comes.
		payload, err := io.ReadAll(io.LimitReader(s.reader, size))
		if err != nil {
			return nil, err
		}
		if int64(len(payload)) != size {
			return nil, io.ErrUnexpectedEOF
		}

		switch opcode {
		case opText, opContinuation:
			message = append(message, payload...)
			if final {
				return message, nil
			}
		case opPing:
			if err := s.write(opPong, payload); err != nil {
				return nil, err
			}
		case opClose:
			return nil, io.EOF
		}
	}
}

// subscribe runs a GraphQL subscription and decodes the given field of every result into
// T. It ends when the server completes it, after an error, or when the caller stops
// iterating. It speaks the protocol of subscriptions-transport-ws, like the Litmus UI,
// because its keep-alive messages prevent proxies from closing quiet connections.
func (c *Client) subscribe[T any](ctx context.Context, field, document string, variables map[string]any) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		fail := func(err error) {
			// Closing the connection hides why it was closed.
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			var none T
			yield(none, err)
		}
		conn, err := c.dial(ctx)
		if err != nil {
			fail(err)
			return
		}
		defer func() { _ = conn.Close() }()
		defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

		start, err := json.Marshal(map[string]any{
			"type": "start", "id": "1", "payload": map[string]any{"query": document, "variables": variables},
		})
		if err != nil {
			fail(fmt.Errorf("encode request: %w", err))
			return
		}
		for _, message := range [][]byte{[]byte(`{"type":"connection_init"}`), start} {
			if err := conn.write(opText, message); err != nil {
				fail(err)
				return
			}
		}

		for {
			raw, err := conn.read()
			if err != nil {
				fail(fmt.Errorf("read %s: %w", field, err))
				return
			}
			var message struct {
				Type    string          `json:"type"`
				Payload json.RawMessage `json:"payload"`
			}
			if err := json.Unmarshal(raw, &message); err != nil {
				fail(fmt.Errorf("decode %s message: %w", field, err))
				return
			}
			switch message.Type {
			case "data":
				value, err := decodeGraphQL[T](field, http.StatusOK, message.Payload)
				if !yield(value, err) || err != nil {
					return
				}
			case "error", "connection_error":
				fail(newSubscriptionError(message.Payload))
				return
			case "complete":
				return
			}
		}
	}
}

// ask returns the first result of a subscription, which is how Litmus answers what it has
// to ask an agent. Agents do not answer when they fail, so it gives up after the timeout
// of the HTTP client.
func (c *Client) ask[T any](ctx context.Context, field, document string, variables map[string]any) (T, error) {
	if c.httpClient.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.httpClient.Timeout)
		defer cancel()
	}
	for value, err := range c.subscribe[T](ctx, field, document, variables) {
		return value, err
	}
	var none T
	return none, fmt.Errorf("%s: the server did not answer", field)
}
