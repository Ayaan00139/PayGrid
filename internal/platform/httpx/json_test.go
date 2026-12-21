package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ayaan00139/PayGrid/internal/platform/httpx"
)

func TestDecodeJSON(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		status int
		want   string
	}{
		{"valid", `{"amount": 500}`, 200, ""},
		{"empty", ``, 400, "body must not be empty"},
		{"malformed", `{"amount": 5`, 400, "malformed JSON"},
		{"wrong type", `{"amount": "500"}`, 400, `field "amount" must be of type int64`},
		{"unknown field", `{"amount": 500, "amout": 5}`, 400, `unknown field "amout"`},
		{"two values", `{"amount": 1}{"amount": 2}`, 400, "body must contain a single json value"},
		{"too large", `{"amount":1, "pad": "}` + strings.Repeat("x", 2<<20) + `"}`, 413, "body must be at most 1048576 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var in struct { //empty destination struct.
					Amount int64 `json:"amount"`
				}
				if err := httpx.DecodeJSON(w, r, &in); err != nil { // tries decoding; if it fails, sends httpx.Error and returns.
					httpx.Error(w, r, err)
					return
				}
				httpx.WriteJSON(w, r, http.StatusOK, in) // if decoding worked, replies 200 with in.
			})
			rr := httptest.NewRecorder()                                                  // fake response box in memory to capture what h writes.
			h.ServeHTTP(rr, httptest.NewRequest("POST", "/", strings.NewReader(tt.body))) // sends a fake POST request containing tt.body into h.

			if rr.Code != tt.status { // checking error function
				//checks the actual HTTP status matches tt.status.
				t.Errorf("status = %d, want %d", rr.Code, tt.status)
			}
			if tt.status != 200 { //for non-200 cases, reads the JSON error out of rr and checks the message matches tt.want.
				if got := decodeError(t, rr).Error.Message; got != tt.want {
					t.Errorf("message: %q, want: %q", got, tt.want)
				}
			}
		})
	}
}
