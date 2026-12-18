package resource

import (
	"context"
	"errors"
)

// Access describes one transition of an acquisition in the host's attempt.
// Never include a URL, local path, credential, or the raw provider error.
type Access struct {
	Repo   string `json:"repo"`
	State  string `json:"state"`
	Locked string `json:"locked,omitempty"`
	Actual string `json:"actual,omitempty"`
}
type accessKey struct{}

func WithAccess(ctx context.Context, record func(Access)) context.Context {
	return context.WithValue(ctx, accessKey{}, record)
}
func observe(ctx context.Context, event Access) {
	if f, ok := ctx.Value(accessKey{}).(func(Access)); ok && f != nil {
		f(event)
	}
}
func accessError(err error) string {
	switch {
	case errors.Is(err, ErrDenied):
		return "denied"
	case errors.Is(err, ErrVersion):
		return "mismatch"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "interrupted"
	default:
		return "failed"
	}
}
