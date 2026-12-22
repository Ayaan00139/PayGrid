// package httpx is the http plumbing every service shares: middle ware, Json helpers and one consistent way to turn errors in responses
package httpx

import (
	"log/slog"
	"net/http"
	"slices"
	"time"
)

// Middleware wraps a handler to add behaviour around every request.
type Middleware func(http.Handler) http.Handler

// chain wraps h in mw. the first middleware is the outermost: it sees the request first and gets the response last
func Chain(h http.Handler, mw ...Middleware) http.Handler {
	for _, m := range slices.Backward(mw) {
		h = m(h)
	}
	return h
}

// statusRecorder is a ResponseWriter that remembers the status code and counts the byte written, which the standard ResponseWriter does'nt expose

// Your Logger middleware wants to log status=404 bytes=9 after a request finishes — but Go's http.ResponseWriter is write-only.
// There is no w.Status() or w.BytesWritten() method on it. So we create a spy

// status int & bytes int store what happened when the handler wrote the response (by overriding WriteHeader and Write
// to record the code and byte count before passing them through to the real ResponseWriter).

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusRecorder) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

// Unwrap lets http.ReponseController reach the real ResponseWriter, for features like Flush that our wrapper doesnt implemnet itself
func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// AccessLog is a middleware that wraps every request, times it, spies on what status code and how many bytes went back,
// and logs one summary line at the end.
func AccessLog(logger *slog.Logger) Middleware {
	// AccessLog is a wrapper around a wrapper: you give it logger once at startup, and it builds and returns the actual Middleware with logger baked in.

	return func(next http.Handler) http.Handler { // Runs once when httpx.Chain wires things up.

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { //Runs every single time an HTTP request arrives.

			start := time.Now()                       // Starts a stopwatch right before the request runs.
			rec := &statusRecorder{ResponseWriter: w} // Wraps the real w in your statusRecorder spy (status starts at 0, bytes starts at 0).
			next.ServeHTTP(rec, r)
			// Runs the rest of the app (the next middlewares + the actual route handler), passing rec instead of w. Everything
			// it writes goes through rec first, so rec catches the status code and byte count.

			if rec.status == 0 { //f the route handler returned without writing anything (neither WriteHeader nor Write), rec.status is still 0
				rec.status = http.StatusOK
			}
			level := slog.LevelInfo
			if rec.status >= 500 {
				level = slog.LevelError
			}
			logger.LogAttrs(r.Context(), level, "request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Duration("duration", time.Since(start)),
				slog.Int("bytes", rec.bytes),
			)
		}) 
	}
}
