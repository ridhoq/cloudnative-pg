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

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"syscall"
	"time"

	"github.com/cloudnative-pg/machinery/pkg/log"
)

// detachedWALReceiverGracePeriod is how long PostgreSQL is given to stop the
// WAL receiver on its own after primary_conninfo was emptied
const detachedWALReceiverGracePeriod = 5 * time.Second

// killProcess sends a signal to a process, and is replaced in tests
var killProcess = syscall.Kill

// IsDetachedForFailover is true while this standby is detached from any
// upstream because of a failover
func (instance *Instance) IsDetachedForFailover() bool {
	return instance.detachedForFailover.Load()
}

// setDetachedForFailover records whether this standby is detached, and since
// when
func (instance *Instance) setDetachedForFailover(detached bool) {
	if detached && !instance.detachedForFailover.Load() {
		instance.detachedSince.Store(time.Now().UnixNano())
	}
	instance.detachedForFailover.Store(detached)
}

// TerminateWALReceiverIfDetached stops a WAL receiver that is still running
// on a standby detached for a failover, once PostgreSQL has had the time to
// stop it on its own. It returns true while a WAL receiver is still running.
func (instance *Instance) TerminateWALReceiverIfDetached(ctx context.Context) (bool, error) {
	if !instance.IsDetachedForFailover() {
		return false, nil
	}

	pid, err := instance.getWALReceiverPID(
		"current_setting('primary_conninfo') = ''")
	if err != nil || pid == 0 {
		return false, err
	}

	if time.Since(time.Unix(0, instance.detachedSince.Load())) < detachedWALReceiverGracePeriod {
		return true, nil
	}

	log.FromContext(ctx).Info("Terminating the WAL receiver of a standby detached for a failover", "pid", pid)
	return true, terminateProcess(pid)
}

// getWALReceiverPID returns the PID of the WAL receiver process, or 0 when
// there is none or the given SQL condition is false
func (instance *Instance) getWALReceiverPID(condition string) (int, error) {
	superUserDB, err := instance.GetSuperUserDB()
	if err != nil {
		return 0, err
	}

	return queryWALReceiverPID(superUserDB, condition)
}

// queryWALReceiverPID returns the PID of the WAL receiver process, or 0 when
// there is none or the given SQL condition is false
func queryWALReceiverPID(db *sql.DB, condition string) (int, error) {
	var pid int
	row := db.QueryRow(fmt.Sprintf(
		"SELECT pid FROM pg_catalog.pg_stat_activity WHERE backend_type = 'walreceiver' AND %s",
		condition))
	if err := row.Scan(&pid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}

	return pid, nil
}

// terminateProcess sends SIGTERM to a PostgreSQL process. The WAL receiver
// is an auxiliary process that pg_terminate_backend does not signal.
func terminateProcess(pid int) error {
	if err := killProcess(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("while terminating process %d: %w", pid, err)
	}
	return nil
}

// TerminateStuckWALReceiver stops a WAL receiver that has been trying to
// connect for longer than timeout, so that PostgreSQL starts a new one with
// the current primary_conninfo. libpq enforces no timeout on the
// non-blocking connection the WAL receiver uses: a connection accepted by
// the kernel of a frozen server, whose postmaster never answers the
// SSLRequest, would otherwise keep the standby waiting indefinitely. It
// returns the PID of the terminated process, or 0.
func (instance *Instance) TerminateStuckWALReceiver(ctx context.Context, timeout time.Duration) (int, error) {
	superUserDB, err := instance.GetSuperUserDB()
	if err != nil {
		return 0, err
	}

	return terminateStuckWALReceiver(ctx, superUserDB, timeout)
}

func terminateStuckWALReceiver(ctx context.Context, db *sql.DB, timeout time.Duration) (int, error) {
	pid, err := queryWALReceiverPID(db, fmt.Sprintf(
		"lower(wait_event) = 'libpqwalreceiverconnect' "+
			"AND backend_start < pg_catalog.now() - interval '%d milliseconds'",
		timeout.Milliseconds()))
	if err != nil || pid == 0 {
		return 0, err
	}

	log.FromContext(ctx).Info("Terminating a WAL receiver stuck connecting to the primary",
		"pid", pid, "timeout", timeout)
	return pid, terminateProcess(pid)
}
