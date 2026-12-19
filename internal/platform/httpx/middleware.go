// package httpx is the http plumbing every service shares: middle ware, Json helpers and one consistent way to turn errors in responses
package httpx

import "net/http"

// Middleware wraps a handler to add behaviour around every request.
type Middleware func(http.Handler) http.Handler
