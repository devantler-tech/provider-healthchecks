// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

package reconciler

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/event"
	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
)

// externalNameKey is the key under which the managed reconciler adds a
// resource's external name to its events and log lines.
const externalNameKey = "external-name"

// namelessRecorder records events without the external name. The resource that
// the event is about already says which one it is.
type namelessRecorder struct{ event.Recorder }

func (r namelessRecorder) WithAnnotations(keysAndValues ...string) event.Recorder {
	return namelessRecorder{r.Recorder.WithAnnotations(withoutExternalName(keysAndValues)...)}
}

// namelessLogger logs without the external name, for the same reason.
type namelessLogger struct{ logging.Logger }

func (l namelessLogger) WithValues(keysAndValues ...any) logging.Logger {
	return namelessLogger{l.Logger.WithValues(withoutExternalName(keysAndValues)...)}
}

// withoutExternalName returns alternating keys and values without the external name.
func withoutExternalName[T any](keysAndValues []T) []T {
	kept := make([]T, 0, len(keysAndValues))
	for i := 0; i < len(keysAndValues); i += 2 {
		if any(keysAndValues[i]) != externalNameKey {
			kept = append(kept, keysAndValues[i:min(i+2, len(keysAndValues))]...)
		}
	}
	return kept
}
