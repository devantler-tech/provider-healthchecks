// SPDX-FileCopyrightText: 2026 The devantler-tech Authors and The Crossplane Authors
//
// SPDX-License-Identifier: Apache-2.0

// Command fakehealthchecks serves the tests' fake Healthchecks on port 8000, so
// that hack/first-use.sh can try the examples in a cluster without an account.
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/devantler-tech/provider-healthchecks/internal/clients/healthchecks/healthcheckstest"
)

func main() {
	server := &http.Server{
		Addr: ":8000",
		// The integrations that examples/check.yaml notifies.
		Handler:           healthcheckstest.Handler("Ops email", "On-call phone"),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}
