package httpx_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/Ayaan00139/PayGrid/internal/platform/apperr"
	"github.com/Ayaan00139/PayGrid/internal/platform/httpx"
)

// errorResponse mirrors the JSON error body, the way a client would see it
type errorResponse struct {
	Error struct {
		Code      string            `json:"code"`
		Message   string            `json:"message"`
		RequestID string            `json:"request_id,omitempty"`
		Fields    map[string]string `json:"fields,omitempty"`
	}
}

func decodeError(t *testing.T, rr *httptest.ResponseRecorder) errorResponse {
	t.Helper()
	if ct := rr.Header().Get("Content-Type"); ct != "application/json" { // checks if response we are getting is a json or not, if not its a bug
		t.Errorf("Content Type: %q, want application/json", ct)
	}
	var body errorResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rr.Body, err)
	}
	return body
}

func TestError(t *testing.T) {
	invalid := &apperr.ValidationError{}
	invalid.Add("amount", "must be positive")
	broke := apperr.NewRule("insufficient_funds", "insufficient_funds")

	tests := []struct {
		name    string
		err     error
		status  int
		code    string
		message string
	}{
		{"not found", fmt.Errorf("account 42: %w", apperr.ErrNotFound), 404, "not_found", "account 42: Not Found"}, // keeps the original ErrNotFound object tucked
		// inside the new error. When httpx.Error runs errors.Is(err, apperr.ErrNotFound), it finds ErrNotFound inside and sends 404.
		{"confict", fmt.Errorf("wallet exists: %w", apperr.ErrConflict), 409, "conflict", "wallet exists: conflict"},
		{"validation", invalid.Err(), 422, "invalid_input", "invalid input: amount"},
		{"rule", fmt.Errorf("wallet 42: %w", broke), 422, "insufficient_funds", "wallet 42: insufficient_funds"},
		{"internal", errors.New("dial tcp 10.0.0.7:5432: refused"), 500, "internal", "internal server error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			httpx.Error(rr, httptest.NewRequest("GET", "/", nil), tt.err) // calls the error function
			// writes the JSON into rr (the fake response).

			if rr.Code != tt.status { // checking error function
				t.Errorf("status = %d, want %d", rr.Code, tt.status)
			}
			body := decodeError(t, rr) // checking decode function
			if body.Error.Code != tt.code || body.Error.Message != tt.message {
				t.Errorf("got %q %q, want %q %q", body.Error.Code, body.Error.Message, tt.code, tt.message)
			}
		})
	}
}
