package node

import (
	"errors"
	"fmt"
	"testing"
)

func TestNodeErrorBasic(t *testing.T) {
	err := NewNodeError(ErrCodeValidation, "missing field", nil)
	if err.Code != ErrCodeValidation {
		t.Errorf("code = %q; want VALIDATION", err.Code)
	}
	if err.Error() != "[VALIDATION] missing field" {
		t.Errorf("Error() = %q", err.Error())
	}
}

func TestNodeErrorWithCause(t *testing.T) {
	cause := errors.New("underlying")
	err := NewNodeError(ErrCodeTimeout, "timed out", cause)
	if err.Unwrap() != cause {
		t.Error("Unwrap should return cause")
	}
	if !errors.Is(err, cause) {
		t.Error("errors.Is should find cause")
	}
}

func TestNodeErrorRetriable(t *testing.T) {
	cases := []struct {
		code     ErrorCode
		retriable bool
	}{
		{ErrCodeValidation, false},
		{ErrCodeInputMissing, false},
		{ErrCodePermanent, false},
		{ErrCodeTimeout, true},
		{ErrCodeRateLimited, true},
		{ErrCodeTemporary, true},
	}
	for _, tc := range cases {
		err := NewNodeError(tc.code, "test", nil)
		if err.IsRetriable() != tc.retriable {
			t.Errorf("%s: IsRetriable() = %v; want %v", tc.code, err.IsRetriable(), tc.retriable)
		}
	}
}

func TestIsRetriableWrapped(t *testing.T) {
	inner := NewNodeError(ErrCodeTimeout, "timed out", nil)
	wrapped := fmt.Errorf("wrapped: %w", inner)

	if !IsRetriable(wrapped) {
		t.Error("IsRetriable should find wrapped retriable error")
	}
}

func TestIsRetriableNonNodeError(t *testing.T) {
	if IsRetriable(errors.New("plain error")) {
		t.Error("plain error should not be retriable")
	}
	if IsRetriable(nil) {
		t.Error("nil should not be retriable")
	}
}
