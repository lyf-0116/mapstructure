package mapstructure

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Error implements the error interface and can represents multiple
// errors that occur in the course of a single decode.
type Error struct {
	Errors []string

	// wrapped keeps the structured errors that produced the strings in
	// Errors, when they are available. It always has the same length as
	// Errors; entries that do not carry a richer type are plain errors
	// created from their message. Callers can use errors.As on the result
	// of WrappedErrors (or Unwrap) to classify failures instead of parsing
	// Error() strings.
	wrapped []error
}

func (e *Error) Error() string {
	points := make([]string, len(e.Errors))
	for i, err := range e.Errors {
		points[i] = fmt.Sprintf("* %s", err)
	}

	sort.Strings(points)
	return fmt.Sprintf(
		"%d error(s) decoding:\n\n%s",
		len(e.Errors), strings.Join(points, "\n"))
}

// WrappedErrors implements the errwrap.Wrapper interface to make this
// return value more useful with the errwrap and go-multierror libraries.
func (e *Error) WrappedErrors() []error {
	if e == nil {
		return nil
	}

	if len(e.wrapped) == len(e.Errors) {
		result := make([]error, len(e.wrapped))
		copy(result, e.wrapped)
		return result
	}

	result := make([]error, len(e.Errors))
	for i, message := range e.Errors {
		result[i] = errors.New(message)
	}
	return result
}

// Unwrap implements the standard library's multi-error unwrapping
// convention so errors.As and errors.Is can inspect the individual
// decoding failures without parsing their rendered strings.
func (e *Error) Unwrap() []error {
	return e.WrappedErrors()
}

// UnusedKeyError reports one or more keys present in the input map that
// no target field claimed. It is only produced when ErrorUnused is set.
type UnusedKeyError struct {
	// Name is the dotted path of the struct being decoded (empty at the
	// root).
	Name string
	// Keys are the source keys that were not used.
	Keys []string
}

func (e *UnusedKeyError) Error() string {
	return fmt.Sprintf("'%s' has invalid keys: %s", e.Name, strings.Join(e.Keys, ", "))
}

// UnsetFieldError reports target fields that were not set by any input
// key. It is only produced when ErrorUnset is set. Unexported fields and
// fields tagged with "-" are never reported.
type UnsetFieldError struct {
	// Name is the dotted path of the struct being decoded (empty at the
	// root).
	Name string
	// Fields are the effective field/tag names that were left unset.
	Fields []string
}

func (e *UnsetFieldError) Error() string {
	return fmt.Sprintf("'%s' has unset fields: %s", e.Name, strings.Join(e.Fields, ", "))
}

// AmbiguousKeyError reports an input key that could be assigned to more
// than one target field under the configured MatchName rules. A key is
// reserved by at most one field, so this conflict is reported rather than
// silently choosing a field based on map iteration order.
type AmbiguousKeyError struct {
	// Name is the dotted path of the struct being decoded (empty at the
	// root).
	Name string
	// Key is the source key that matched more than one field.
	Key string
	// Fields are the effective field/tag names competing for Key, in the
	// order the fields were visited.
	Fields []string
}

func (e *AmbiguousKeyError) Error() string {
	return fmt.Sprintf(
		"'%s' key '%s' matches more than one field: %s",
		e.Name, e.Key, strings.Join(e.Fields, ", "))
}

func appendErrors(errors []string, err error) []string {
	switch e := err.(type) {
	case *Error:
		return append(errors, e.Errors...)
	default:
		return append(errors, e.Error())
	}
}

// appendStructError records a structured failure together with the
// rendered string kept in Error.Errors, keeping the two slices aligned
// for WrappedErrors/Unwrap.
func appendStructError(messages []string, wrapped []error, err error) ([]string, []error) {
	switch e := err.(type) {
	case *Error:
		for i, message := range e.Errors {
			messages = append(messages, message)
			if len(e.wrapped) == len(e.Errors) {
				wrapped = append(wrapped, e.wrapped[i])
			} else {
				wrapped = append(wrapped, errors.New(message))
			}
		}
	default:
		messages = append(messages, err.Error())
		wrapped = append(wrapped, err)
	}
	return messages, wrapped
}
