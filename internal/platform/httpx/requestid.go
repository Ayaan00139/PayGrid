package httpx

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"

	"github.com/Ayaan00139/PayGrid/internal/platform/logging"
)

// RequestIDHeader carries a request's ID between services, and back to the client
const RequestIDHeader = "X-Request-ID"

type requestIDKey struct{}

// RequestID gives every request an ID. It keeps a valid ID sent by the caller,
// so one ID can follow a request across services, and makes a new one
// otherwise. The ID goes into the context, onto every log line, and back to
// the client in the response header.

// this func makes sure every request has an ID and attaches it to ctx so both your code and your logs can see it:

// func which goes first in middleware
func RequestID(next http.Handler) http.Handler { // reads/generates the ID and puts it into r.Context() before calling your handler.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader) // checks if the caller already sent an ID
		if !validRequestID(id) {
			id = rand.Text()
		}
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		// stores the raw string so other handlers/services can grab the ID later (e.g., to forward it in an outgoing HTTP call or save it in a DB).
		ctx = logging.With(ctx, slog.String("request_id", id))
		// hands it to your logger's contextHandler so every log.InfoContext(ctx, ...) line automatically includes request_id=<id>.
		w.Header().Set(RequestIDHeader, id) //sends it back to the client.
		next.ServeHTTP(w, r.WithContext(ctx)) // handler receives rec as its "w" so that we it calls (*statusRecorder).WriteHeader(201) directly
	})
}

// RequestIDFrom returns the ID of the request that ctx belongs to, or ""
func RequestIDFrom(ctx context.Context) string { // pulls the id back and returns it so we can store it in a variable
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// validRequestID accepts up to 64 letters, digits, dashes, and underscores, and returns bool based on if its valid or not.
// The header comes from the client, and we copy it into ours logs and reponses.
func validRequestID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id { // means every character of id
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}
