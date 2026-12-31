package litmus

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ErrNotFound matches, through [errors.Is], an [APIError] for a missing resource.
//
// [Client.GetProject] never returns it: for a project that does not exist, Litmus answers
// a generic server error to admins, and to other users the same "unauthorized" as for a
// project they are not a member of. Use [Client.GetProjectRole] to tell.
var ErrNotFound = errors.New("not found")

// ErrMissingArgument is returned, without calling the server, when a mandatory
// argument is empty.
var ErrMissingArgument = errors.New("missing argument")

// APIError is an error reported by the Litmus server.
type APIError struct {
	// StatusCode is the HTTP status. GraphQL errors usually come with 200.
	StatusCode int
	// Code is the error identifier of the authentication service, such as
	// "unauthorized". It is empty for GraphQL errors.
	Code string
	// Message is the description given by the server.
	Message string
}

func (e *APIError) Error() string {
	switch {
	case e.Code == "" || e.Code == e.Message:
		return fmt.Sprintf("litmus: %s (status %d)", e.Message, e.StatusCode)
	case e.Message == "":
		return fmt.Sprintf("litmus: %s (status %d)", e.Code, e.StatusCode)
	default:
		return fmt.Sprintf("litmus: %s: %s (status %d)", e.Code, e.Message, e.StatusCode)
	}
}

// Is reports whether the error means target. It supports [ErrNotFound].
func (e *APIError) Is(target error) bool {
	return target == ErrNotFound &&
		(e.Code == "user does not exist" ||
			e.Code == "project does not exist" ||
			strings.Contains(e.Message, "no documents in result") ||
			strings.Contains(e.Message, "no matching experiment") ||
			strings.Contains(e.Message, "experiment already deleted"))
}

func newRESTError(status int, raw []byte) error {
	var body struct {
		Error       string `json:"error"`
		Description string `json:"errorDescription"`
		Message     string `json:"message"`
	}
	// The body may come from a proxy and not be JSON: the status is enough then.
	_ = json.Unmarshal(raw, &body)

	apiErr := &APIError{StatusCode: status, Code: body.Error, Message: body.Description}
	if apiErr.Message == "" {
		apiErr.Message = body.Message
	}
	if apiErr.Code == "" && apiErr.Message == "" {
		apiErr.Message = http.StatusText(status)
	}
	return apiErr
}

type graphQLError struct {
	Message string `json:"message"`
}

func newGraphQLError(status int, errs []graphQLError) error {
	messages := make([]string, len(errs))
	for i, err := range errs {
		messages[i] = err.Message
	}
	return &APIError{StatusCode: status, Message: strings.Join(messages, "; ")}
}

// newSubscriptionError reads the errors that end a subscription, a list or a single one
// depending on what failed.
func newSubscriptionError(raw []byte) error {
	var errs []graphQLError
	if json.Unmarshal(raw, &errs) != nil {
		var one graphQLError
		_ = json.Unmarshal(raw, &one)
		errs = append(errs, one)
	}
	return newGraphQLError(http.StatusOK, errs)
}

// require takes name, value pairs and fails on the first empty value.
func require(pairs ...string) error {
	for i := 0; i < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			return fmt.Errorf("%w: %s", ErrMissingArgument, pairs[i])
		}
	}
	return nil
}
