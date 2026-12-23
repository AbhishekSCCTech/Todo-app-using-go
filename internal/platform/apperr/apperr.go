// Package apperr defines the error kinds that services return.
// The kinds are mapped to HTTP status codes in exactly one place: httpx.EncodeError.
package apperr

import "errors"

type Kind int

const (
	BadRequest Kind = iota + 1
	Validation
	Unauthorized
	NotFound
	Conflict
	TooManyRequests
	Unavailable
)

type Error struct {
	Kind    Kind
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.Err }

func New(kind Kind, message string) *Error {
	return &Error{Kind: kind, Message: message}
}

func Wrap(kind Kind, message string, err error) *Error {
	return &Error{Kind: kind, Message: message, Err: err}
}

// Is reports whether err is an *Error of the given kind.
func Is(err error, kind Kind) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == kind
}
