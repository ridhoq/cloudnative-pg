/*
Copyright © contributors to CloudNativePG, established as
CloudNativePG a Series of LF Projects, LLC.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

SPDX-License-Identifier: Apache-2.0
*/

package lifecycle

import (
	"context"
	"time"

	"github.com/cloudnative-pg/machinery/pkg/log"

	"github.com/cloudnative-pg/cloudnative-pg/pkg/management/postgres"
)

const (
	// stuckWALReceiverCheckInterval is how often the WAL receiver is checked
	stuckWALReceiverCheckInterval = 2 * time.Second

	// stuckWALReceiverTimeout is how long a WAL receiver may stay connecting
	stuckWALReceiverTimeout = 10 * time.Second
)

// StuckWALReceiverTerminator implements the Runnable interface and stops
// a WAL receiver that has been connecting for too long, see
// postgres.Instance.TerminateStuckWALReceiver
type StuckWALReceiverTerminator struct {
	instance *postgres.Instance
}

// NewStuckWALReceiverTerminator returns a new StuckWALReceiverTerminator
func NewStuckWALReceiverTerminator(instance *postgres.Instance) *StuckWALReceiverTerminator {
	return &StuckWALReceiverTerminator{instance: instance}
}

// Start checks the WAL receiver periodically until the context is done
func (t *StuckWALReceiverTerminator) Start(ctx context.Context) error {
	contextLogger := log.FromContext(ctx).WithName("stuck_wal_receiver")
	ticker := time.NewTicker(stuckWALReceiverCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}

		if !t.instance.CanCheckReadiness() || t.instance.IsFenced() || t.instance.MightBeUnavailable() {
			continue
		}

		// The designated primary of a replica cluster streams from an
		// external server, whose connection time is not ours to bound
		cluster := t.instance.GetClusterOrDefault()
		if cluster.IsReplica() && cluster.Status.TargetPrimary == t.instance.GetPodName() {
			continue
		}

		if _, err := t.instance.TerminateStuckWALReceiver(ctx, stuckWALReceiverTimeout); err != nil {
			contextLogger.Debug("Cannot check the WAL receiver, will retry", "error", err)
		}
	}
}
