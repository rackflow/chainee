// Package doctor checks that a platform is reachable and coherent.
package doctor

import (
	"context"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

// Status is the outcome of one check.
type Status string

// Outcomes.
const (
	OK      Status = "ok"
	Warn    Status = "warn"
	Fail    Status = "fail"
	Skipped Status = "skipped"
)

// Check is one diagnosis.
type Check struct {
	Name   string `json:"name" yaml:"name"`
	Status Status `json:"status" yaml:"status"`
	Detail string `json:"detail,omitempty" yaml:"detail,omitempty"`
	Fix    string `json:"fix,omitempty" yaml:"fix,omitempty"`
}

// Failing reports whether any check failed outright.
func Failing(checks []Check) bool {
	for _, c := range checks {
		if c.Status == Fail {
			return true
		}
	}
	return false
}

// Summary counts the outcomes.
func Summary(checks []Check) (ok, warn, fail, skipped int) {
	for _, c := range checks {
		switch c.Status {
		case OK:
			ok++
		case Warn:
			warn++
		case Fail:
			fail++
		case Skipped:
			skipped++
		}
	}
	return
}

func fail(name string, err error, fix string) Check {
	if forbidden(err) {
		return Check{Name: name, Status: Skipped, Detail: "not visible with your permissions"}
	}
	return Check{Name: name, Status: Fail, Detail: err.Error(), Fix: fix}
}

func detailf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

var _ = context.Background

// forbidden reports whether an error means "you are not allowed to look", which
// is not the same as "this is broken". A tenant's credentials see a small part of
// the platform, and a check outside that part must be skipped rather than failed:
// a user reading five red rows would conclude the platform is down.
func forbidden(err error) bool {
	return apierrors.IsForbidden(err) || strings.Contains(strings.ToLower(err.Error()), "forbidden")
}
