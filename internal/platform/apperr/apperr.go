// Package apperr defines the errors our services share. They Describe what went wrong, not how to report it: Http, and later gRCP, map them to codes
package apperr

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// wrap these to add details: fmt.Errorf("account %s: %w", id, apperr.ErrNotFound)
var (
	// ErrNotFound means the request resouces doesnt exist
	ErrNotFound = errors.New("Not Found")
	// ErrConflict means the request clashes with the current state, such as creating something that alr exists
	ErrConflict = errors.New("conflict")
)

// ValidationError reports which fields of a request are invalid and why
type ValidationError struct { // this struct cause it carries data
	Fields map[string]string // a map of field name to problem
}

// Add records a problem with one field
func (v *ValidationError) Add(field, problem string) {
	if v.Fields == nil {
		v.Fields = make(map[string]string)
	}
	v.Fields[field] = problem
}

// Err returns v if any field is invalid, and nil otherwise. Always return Err(), never v itself: a nil *ValidationError inside an error isnt null
func (v *ValidationError) Err() error { // Err() is the function you call at the end of checking a form: if the list is empty, return nil; if not, return v.
	if len(v.Fields) == 0 {
		return nil
	}
	return v
}

// Go has a rule: any struct can be returned as an error ONLY if it has an Error() string function.
// That function just returns the error text (like "email is missing").
func (v *ValidationError) Error() string {
	fields := slices.Sorted(maps.Keys(v.Fields))
	return "invalid input: " + strings.Join(fields, ", ")
}

// RuleError means a request was valid, but breaks a business rule, like spending more then a wallet holds. Code is a stable reason, like
// insufficient_funds, that clients can branch on
type RuleError struct {
	Code    string
	Message string
}

// NewRule returns a RuleError. Declare one per rule as a package variable, and wrap it to add details: fmt.Errorf("wallet %s: %w", id, ErrInsufficientFunds)
func NewRule(code, message string) *RuleError {
	return &RuleError{Code: code, Message: message}
}

func (e *RuleError) Error() string {
	return e.Message
}
