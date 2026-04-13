package node

import "fmt"

// ErrorCode classifies a node error for runtime handling (retry vs dead-letter).
type ErrorCode string

const (
	// ErrCodeValidation — data problem, not retriable.
	ErrCodeValidation ErrorCode = "VALIDATION"

	// ErrCodeInputMissing — expected input port has no packet.
	ErrCodeInputMissing ErrorCode = "INPUT_MISSING"

	// ErrCodeTimeout — transient, retriable.
	ErrCodeTimeout ErrorCode = "TIMEOUT"

	// ErrCodeRateLimited — transient, retriable.
	ErrCodeRateLimited ErrorCode = "RATE_LIMITED"

	// ErrCodeTemporary — transient, retriable.
	ErrCodeTemporary ErrorCode = "TEMPORARY"

	// ErrCodePermanent — permanent failure, move to dead letter immediately.
	ErrCodePermanent ErrorCode = "PERMANENT"
)

// NodeError is a typed error returned by node handlers. The runtime inspects
// the Code to decide whether to retry or dead-letter the packet.
type NodeError struct {
	Code    ErrorCode
	Message string
	Cause   error
}

// NewNodeError creates a NodeError. cause may be nil.
func NewNodeError(code ErrorCode, message string, cause error) *NodeError {
	return &NodeError{Code: code, Message: message, Cause: cause}
}

// Error implements the error interface.
func (e *NodeError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Unwrap returns the underlying cause for errors.Is/As support.
func (e *NodeError) Unwrap() error {
	return e.Cause
}

// IsRetriable returns true if the error code indicates a transient failure.
func (e *NodeError) IsRetriable() bool {
	switch e.Code {
	case ErrCodeTimeout, ErrCodeRateLimited, ErrCodeTemporary:
		return true
	default:
		return false
	}
}

// IsRetriable checks if any error in the chain is a retriable NodeError.
func IsRetriable(err error) bool {
	var ne *NodeError
	if AsNodeError(err, &ne) {
		return ne.IsRetriable()
	}
	return false
}

// AsNodeError attempts to extract a *NodeError from an error chain.
func AsNodeError(err error, target **NodeError) bool {
	if err == nil {
		return false
	}
	if ne, ok := err.(*NodeError); ok {
		*target = ne
		return true
	}
	// Walk the chain via Unwrap.
	type unwrapper interface {
		Unwrap() error
	}
	if u, ok := err.(unwrapper); ok {
		return AsNodeError(u.Unwrap(), target)
	}
	return false
}
