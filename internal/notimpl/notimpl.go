// Package notimpl provides the error returned by every unfinished part of
// Lattice. Each error names the task in docs/TASKS.md that will remove it,
// so `grep -rn LT-401` finds both the stub and the task.
package notimpl

import (
	"errors"
	"fmt"
)

// Error reports a feature that is specified but not built yet.
type Error struct {
	Task    string // task ID, e.g. "LT-401"
	Feature string // short description of the missing feature
}

func (e *Error) Error() string {
	return fmt.Sprintf("not implemented: %s (task %s)", e.Feature, e.Task)
}

// New returns a not-implemented error for the given task.
func New(task, feature string) error {
	return &Error{Task: task, Feature: feature}
}

// Is reports whether err is (or wraps) a not-implemented error.
func Is(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// TaskOf returns the task ID carried by err, or "" if err is not a
// not-implemented error.
func TaskOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Task
	}
	return ""
}
