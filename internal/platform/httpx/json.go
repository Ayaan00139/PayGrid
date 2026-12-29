package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
)

// Json.go is a file for json helpers like writeBody() and all

// maxBodyBytes caps request bodies. Our requests are tiny, and cap stops client from making us read a huge body into memory
const maxBodyBytes = 1 << 20 // 1 MiB

// WriteJson sends v as json with given status. It encodes v before writing anything, so a encoding bug becomes a clean 500 instead of half a response
func WriteJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	body, err := json.Marshal(v) // converts v to JSON bytes in memory.
	// The point of json.Marshal first is catching encoding failures before headers go out
	if err != nil {
		Error(w, r, fmt.Errorf("encode response: %w", err))
		return
	}
	writeBody(w, status, body)
}

func writeBody(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(append(body, '\n'))
}

// DecodeJSON reads the request body into dst. It is strict on purpose: one JSON value, at most 1 MiB, and no fields that dst doesnt have.
// Problems come back as errors that Error turns into a 400 or a 413
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)) // creates a JSON reader capped at 1 MiB.
	dec.DisallowUnknownFields()                                          // fails if the JSON has any extra/typoed field not in dst.
	if err := dec.Decode(dst); err != nil {                              //dst is the variable in which i am decoding the body so its like a place in memory so it can decode it in memory
		// parses the JSON into dst; if it fails, decodeError(err) converts it to a 400 or 413 error.
		return decodeError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		// tries reading a second value into an empty throwaway struct. Normally there's nothing left, so Go returns io.EOF ("end of file").
		// If it's not io.EOF, there's trailing junk or a 2nd JSON object → rejects it.
		return badRequest("body must contain a single json value")
	}
	return nil
}

// requestError is a problem with the request itself, such as a body that isnt valid JSON, rather than with what is asks to do
type requestError struct {
	status int
	code   string
	msg    string
}

// Without Error() string, badRequest and decodeError wouldn't be allowed to return &requestError{...} as an error
func (e *requestError) Error() string { return e.msg } // makes *requestError count as a Go error (just returns e.msg).

func badRequest(msg string) error { //shortcut to create a 400 "bad_request" error without typing
	return &requestError{http.StatusBadRequest, "bad_request", msg}
}

// New Error returns an error that Error sends with exactly this status and code.
// It's for the problem with the request itself, like a missing header.
func NewError(status int, code, msg string) error {
	return &requestError{status, code, msg}
}

// decodeError turns encoding/json error's messages a client can act on.
func decodeError(err error) error { // translates Go's ugly JSON error into a clean 400 / 413 requestError (calling badRequest(...) for 400s).
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var sizeErr *http.MaxBytesError
	switch {
	case errors.Is(err, io.EOF):
		return badRequest("body must not be empty")
	case errors.As(err, &syntaxErr):
		return badRequest(fmt.Sprintf("malformed JSON at byte %d", syntaxErr.Offset))
	case errors.Is(err, io.ErrUnexpectedEOF):
		return badRequest("malformed JSON")
	case errors.As(err, &typeErr):
		return badRequest(fmt.Sprintf("field %q must be of type %s", typeErr.Field, typeErr.Type))
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		// encoding/json has no error type for this case, only the message.
		return badRequest(strings.TrimPrefix(err.Error(), "json: "))
	case errors.As(err, &sizeErr):
		msg := fmt.Sprintf("body must be at most %d bytes", sizeErr.Limit)
		return &requestError{http.StatusRequestEntityTooLarge, "body_too_large", msg}
	default:
		return badRequest("invalid JSON body")
	}
}

// Recover turns a panic in a handler into a 500 JSON error, and logs it with its stack trace.
func Recover(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				v := recover()
				if v == nil { // if there is no panic
					return
				}
				if v == http.ErrAbortHandler {
					panic(v) // a delibrate abort:let net/http handle it
				}
				logger.ErrorContext(r.Context(), "panic recovered",
					"panic", v,
					"stack", string(debug.Stack()),
				)
				writeError(w, r, http.StatusInternalServerError, errorDetail{
					Code:    "internal",
					Message: "internal server error",
				})
			}()
			next.ServeHTTP(w, r)
		})
	}
}
