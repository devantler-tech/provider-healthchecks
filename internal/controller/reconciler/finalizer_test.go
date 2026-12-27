// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package reconciler

import (
	"context"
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

// manager is a fake manager that also records events.
type manager struct {
	*xpfake.Manager
	recorder *record.FakeRecorder
}

func (m manager) GetEventRecorderFor(string) record.EventRecorder { return m.recorder }

// checkFixture is one stored Check and the reconciler that Setup uses for its kind.
type checkFixture struct {
	kube       client.Client
	key        client.ObjectKey
	recorder   *record.FakeRecorder
	reconciler *managed.Reconciler
}

func newCheckFixture(t *testing.T, name string, log logging.Logger, external managed.TypedExternalClientFns[*v1alpha1.Check]) checkFixture {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := v1alpha1.SchemeBuilder.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cr := &v1alpha1.Check{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: name}}
	// The API server sets this default. Without it the reconciler is paused.
	cr.SetManagementPolicies(xpv2.ManagementPolicies{xpv2.ManagementActionAll})
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cr).WithStatusSubresource(cr).Build()
	external.DisconnectFn = func(context.Context) error { return nil }
	flags := &feature.Flags{}
	flags.Enable(feature.EnableBetaManagementPolicies)
	recorder := record.NewFakeRecorder(20)
	return checkFixture{
		kube: kube, key: client.ObjectKeyFromObject(cr), recorder: recorder,
		reconciler: newReconciler(manager{&xpfake.Manager{Client: kube, Scheme: scheme}, recorder},
			controller.Options{Logger: log, Features: flags},
			Kind{
				GroupKind: v1alpha1.CheckGroupKind,
				GVK:       v1alpha1.CheckGroupVersionKind,
				Options: []managed.ReconcilerOption{managed.WithTypedExternalConnector(
					managed.TypedExternalConnectorFn[*v1alpha1.Check](func(context.Context, *v1alpha1.Check) (managed.TypedExternalClient[*v1alpha1.Check], error) {
						return external, nil
					}))},
			}),
	}
}

// reconcile reconciles the Check and returns it as it is stored then.
func (f checkFixture) reconcile(t *testing.T) *v1alpha1.Check {
	t.Helper()
	if _, err := f.reconciler.Reconcile(t.Context(), reconcile.Request{NamespacedName: f.key}); err != nil {
		t.Fatal(err)
	}
	got := &v1alpha1.Check{}
	if err := f.kube.Get(t.Context(), f.key, got); err != nil {
		t.Fatal(err)
	}
	return got
}

// TestFirstReconcileKeepsStatus adopts an existing resource with the reconciler
// that Setup uses. The first reconcile adds the finalizer, and must also store
// the status that Observe set.
func TestFirstReconcileKeepsStatus(t *testing.T) {
	got := newCheckFixture(t, "existing", logging.NewNopLogger(), managed.TypedExternalClientFns[*v1alpha1.Check]{
		ObserveFn: func(_ context.Context, cr *v1alpha1.Check) (managed.ExternalObservation, error) {
			cr.SetConditions(xpv2.Available())
			return managed.ExternalObservation{ResourceExists: true, ResourceUpToDate: true}, nil
		},
	}).reconcile(t)
	if !meta.FinalizerExists(got, managed.FinalizerName) {
		t.Errorf("finalizers = %v, want %s", got.GetFinalizers(), managed.FinalizerName)
	}
	if c := got.GetCondition(xpv2.TypeSynced); c.Reason != xpv2.ReasonReconcileSuccess {
		t.Errorf("Synced condition = %+v, want ReconcileSuccess", c)
	}
	if c := got.GetCondition(xpv2.TypeReady); c.Reason != xpv2.ReasonAvailable {
		t.Errorf("Ready condition = %+v, want Available", c)
	}
}
