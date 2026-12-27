package log

import (
	"context"
	"errors"
	"fmt"
)

// Outcome describes one completed operation. Business is optional and never
// inferred from an HTTP response, transport error or successful DB write.
type Outcome struct {
	Err                      error
	Status, Business, Reason string
	HTTPStatus               int
}

const (
	Success   = "SUCCESS"
	Failure   = "ERROR"
	Degraded  = "DEGRADED"
	Retry     = "RETRY"
	Skipped   = "SKIPPED"
	Cancelled = "CANCELLED"
	Timeout   = "TIMEOUT"
)

func ValidStatus(s string) bool {
	switch s {
	case Success, Failure, Degraded, Retry, Skipped, Cancelled, Timeout:
		return true
	}
	return false
}
func ValidBusiness(s string) bool { return s == Success || s == Failure || s == Skipped }
func (e *Event) complete(o Outcome) {
	s := o.Status
	switch {
	case errors.Is(o.Err, context.DeadlineExceeded) || o.Err == Code("TIMEOUT"):
		s = Timeout
	case errors.Is(o.Err, context.Canceled):
		s = Cancelled
	case o.Err != nil:
		s = Failure
	case s == "":
		s = Success
	}
	e.Extra.Status = s
	e.Extra.Business = o.Business
	e.Extra.Reason = o.Reason
	e.Extra.HTTPStatus = o.HTTPStatus
	e.Failed = s == Failure || s == Timeout
	if s == Timeout {
		e.Extra.Timeout = true
	}
	if e.Failed {
		if o.Err != nil {
			e.Extra.ErrorType = fmt.Sprintf("%T", o.Err)
		}
		e.Code = s
		if code, ok := o.Err.(Code); ok {
			e.Code = string(code)
		}
	}
}
func (e Event) noteworthy() bool {
	return e.Extra.Status == Degraded || e.Extra.Status == Retry || e.Extra.Business == Failure
}
