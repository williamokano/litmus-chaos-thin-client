package litmus

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Time is a timestamp in Unix milliseconds. Litmus sends it as a number over
// REST and as a string over GraphQL; both decode. Unset values are the zero time.
type Time struct{ time.Time }

// UnmarshalJSON implements [encoding/json.Unmarshaler].
func (t *Time) UnmarshalJSON(raw []byte) error {
	value := strings.Trim(string(raw), `"`)
	if value == "" || value == "0" || value == "null" {
		*t = Time{}
		return nil
	}
	millis, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return fmt.Errorf("parse timestamp: %w", err)
	}
	t.Time = time.UnixMilli(millis)
	return nil
}

// MarshalJSON implements [encoding/json.Marshaler].
func (t Time) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte("0"), nil
	}
	return strconv.AppendInt(nil, t.UnixMilli(), 10), nil
}

// UserRef identifies who created or updated a resource.
type UserRef struct {
	UserID   string `json:"userID"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

// Audit holds the bookkeeping fields shared by all resources.
type Audit struct {
	CreatedAt Time    `json:"createdAt"`
	CreatedBy UserRef `json:"createdBy"`
	UpdatedAt Time    `json:"updatedAt"`
	UpdatedBy UserRef `json:"updatedBy"`
	IsRemoved bool    `json:"isRemoved"`
}

// Pagination selects a page of results. Page starts at 0.
type Pagination struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
}
