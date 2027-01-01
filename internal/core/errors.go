// Package core implements Oxtan's profile management, security checks, and MySQL execution.
package core

import "fmt"

// ErrorKind categorizes Oxtan errors for exit-code mapping.
type ErrorKind int

const (
	ErrKindRuntime ErrorKind = iota
	ErrKindConfiguration
	ErrKindProfileNotFound
	ErrKindSecurity
	ErrKindConnection
	ErrKindQuery
	ErrKindUsage
)

// OxtanError is a structured error with an optional remediation hint.
type OxtanError struct {
	Kind    ErrorKind
	Message string
	FixHint string
}

func (e *OxtanError) Error() string {
	return e.Message
}

// FormatError renders the error line and optional hint.
func (e *OxtanError) FormatError(includeHint bool) string {
	if includeHint && e.FixHint != "" {
		return fmt.Sprintf("Error: %s\nHint: %s", e.Message, e.FixHint)
	}
	return fmt.Sprintf("Error: %s", e.Message)
}

func NewConfigError(msg, hint string) *OxtanError {
	return &OxtanError{Kind: ErrKindConfiguration, Message: msg, FixHint: hint}
}

func NewProfileNotFoundError(msg, hint string) *OxtanError {
	return &OxtanError{Kind: ErrKindProfileNotFound, Message: msg, FixHint: hint}
}

func NewSecurityError(msg, hint string) *OxtanError {
	return &OxtanError{Kind: ErrKindSecurity, Message: msg, FixHint: hint}
}

func NewConnectionError(msg, hint string) *OxtanError {
	return &OxtanError{Kind: ErrKindConnection, Message: msg, FixHint: hint}
}

func NewQueryError(msg, hint string) *OxtanError {
	return &OxtanError{Kind: ErrKindQuery, Message: msg, FixHint: hint}
}

func NewUsageError(msg, hint string) *OxtanError {
	return &OxtanError{Kind: ErrKindUsage, Message: msg, FixHint: hint}
}
