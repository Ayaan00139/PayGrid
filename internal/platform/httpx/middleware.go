// package httpx is the http plumbing every service shares: middle ware, Json helpers and one consistent way to turn errors in responses
package httpx

import (
	"net/http"
	"slices"
)

// Middleware wraps a handler to add behaviour around every request.
type Middleware func(http.Handler) http.Handler

// chain wraps h in mw. the first middleware is the outermost: it sees the request first and gets the response last
func Chain(h http.Handler, mw ...Middleware) http.Handler{
	for _, m:=range slices.Backward(mw){
		h=m(h)
	}
	return h
}

// statusRecorder is a ResponseWriter that remembers the status code and counts the byte written, which the standard ResponseWriter does'nt expose 

// Your Logger middleware wants to log status=404 bytes=9 after a request finishes — but Go's http.ResponseWriter is write-only. 
// There is no w.Status() or w.BytesWritten() method on it.

// status int & bytes int store what happened when the handler wrote the response (by overriding WriteHeader and Write 
// to record the code and byte count before passing them through to the real ResponseWriter).

type statusRecorder struct{
	http.ResponseWriter
	status int
	bytes int
}

func (w *statusRecorder) Write(status int){
	if w.status==0{
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ReponseController reach the real ResponseWriter, for features like Flush that our wrapper doesnt implemnet itself
func (w *statusRecorder) Unwrap() http.ResponseWriter{
	return w.ResponseWriter
} 

