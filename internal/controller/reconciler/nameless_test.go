// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package reconciler

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"

	"github.com/devantler-tech/provider-healthchecks/apis/v1alpha1"
)

// lineLogger keeps every line with all its values.
type lineLogger struct {
	lines  *[]string
	values []any
}

func (l lineLogger) Info(msg string, keysAndValues ...any) {
	*l.lines = append(*l.lines, fmt.Sprint(msg, l.values, keysAndValues))
}

func (l lineLogger) Debug(msg string, keysAndValues ...any) { l.Info(msg, keysAndValues...) }

func (l lineLogger) WithValues(keysAndValues ...any) logging.Logger {
	return lineLogger{lines: l.lines, values: append(append([]any{}, l.values...), keysAndValues...)}
}

// TestEventsAndLogsLeaveOutTheExternalName creates a resource and then updates
// it, with the reconciler that Setup uses. Both record an event and log lines,
// and the resource has an external name in both.
func TestEventsAndLogsLeaveOutTheExternalName(t *testing.T) {
	const name = "11111111-2222-4333-8444-555555555555"
	var lines []string
	f := newCheckFixture(t, "nightly-backup", lineLogger{lines: &lines}, managed.TypedExternalClientFns[*v1alpha1.Check]{
		ObserveFn: func(_ context.Context, cr *v1alpha1.Check) (managed.ExternalObservation, error) {
			return managed.ExternalObservation{ResourceExists: meta.GetExternalName(cr) != ""}, nil
		},
		CreateFn: func(_ context.Context, cr *v1alpha1.Check) (managed.ExternalCreation, error) {
			meta.SetExternalName(cr, name)
			return managed.ExternalCreation{}, nil
		},
		UpdateFn: func(context.Context, *v1alpha1.Check) (managed.ExternalUpdate, error) {
			return managed.ExternalUpdate{}, nil
		},
	})
	f.reconcile(t)
	if got := meta.GetExternalName(f.reconcile(t)); got != name {
		t.Fatalf("external name = %q, want %q", got, name)
	}

	close(f.recorder.Events)
	var events []string
	for e := range f.recorder.Events {
		events = append(events, e)
	}
	recorded, logged := strings.Join(events, "\n"), strings.Join(lines, "\n")
	for _, want := range []string{"CreatedExternalResource", "UpdatedExternalResource"} {
		if !strings.Contains(recorded, want) {
			t.Errorf("events = %q, want %s", recorded, want)
		}
	}
	// The other values stay.
	for _, want := range []string{"requested creation of external resource", "requested update of external resource", "nightly-backup"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log = %q, want %s", logged, want)
		}
	}
	if strings.Contains(recorded, name) {
		t.Errorf("events = %q, want no external name", recorded)
	}
	if strings.Contains(logged, name) {
		t.Errorf("log = %q, want no external name", logged)
	}
}
