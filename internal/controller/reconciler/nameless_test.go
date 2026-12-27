// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package reconciler

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/controller"
	"github.com/crossplane/crossplane-runtime/v2/pkg/feature"
	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	xpfake "github.com/crossplane/crossplane-runtime/v2/pkg/resource/fake"
	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/devantler-tech/provider-healthchecks/apis/v1alpha1"
)

// recordingManager is a fake manager whose events the test reads.
type recordingManager struct {
	*xpfake.Manager
	recorder *record.FakeRecorder
}

func (m recordingManager) GetEventRecorderFor(string) record.EventRecorder { return m.recorder }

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
	scheme := runtime.NewScheme()
	if err := v1alpha1.SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cr := &v1alpha1.Check{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "nightly-backup"}}
	// The API server sets this default. Without it the reconciler is paused.
	cr.SetManagementPolicies(xpv2.ManagementPolicies{xpv2.ManagementActionAll})
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cr).WithStatusSubresource(cr).Build()
	external := managed.TypedExternalClientFns[*v1alpha1.Check]{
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
		DisconnectFn: func(context.Context) error { return nil },
	}
	flags := &feature.Flags{}
	flags.Enable(feature.EnableBetaManagementPolicies)
	var lines []string
	recorder := record.NewFakeRecorder(20)
	r := newReconciler(recordingManager{&xpfake.Manager{Client: kube, Scheme: scheme}, recorder},
		controller.Options{Logger: lineLogger{lines: &lines}, Features: flags},
		Kind{
			GroupKind: v1alpha1.CheckGroupKind,
			GVK:       v1alpha1.CheckGroupVersionKind,
			Options: []managed.ReconcilerOption{managed.WithTypedExternalConnector(
				managed.TypedExternalConnectorFn[*v1alpha1.Check](func(context.Context, *v1alpha1.Check) (managed.TypedExternalClient[*v1alpha1.Check], error) {
					return external, nil
				}))},
		})

	key := client.ObjectKeyFromObject(cr)
	for range 2 {
		if _, err := r.Reconcile(t.Context(), reconcile.Request{NamespacedName: key}); err != nil {
			t.Fatal(err)
		}
	}
	got := &v1alpha1.Check{}
	if err := kube.Get(t.Context(), key, got); err != nil {
		t.Fatal(err)
	}
	if meta.GetExternalName(got) != name {
		t.Fatalf("external name = %q, want %q", meta.GetExternalName(got), name)
	}

	close(recorder.Events)
	var events []string
	for e := range recorder.Events {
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
