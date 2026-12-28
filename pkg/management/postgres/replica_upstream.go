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
	"os"
	"path"
	"slices"
	"strings"

	apiv1 "github.com/cloudnative-pg/cloudnative-pg/api/v1"
	"github.com/cloudnative-pg/cloudnative-pg/pkg/configfile"
	"github.com/cloudnative-pg/cloudnative-pg/pkg/management/postgres/constants"
)

// mustDetachFromUpstream tells whether a standby must not stream from anyone.
//
// During a failover every standby is detached, so that a former primary
// which is still running, for example frozen and then thawed, cannot obtain
// a synchronous acknowledgement after another instance has been promoted.
// The operator waits for the reachable standbys to confirm it before
// electing the new primary. A standby stays detached until the elected
// instance becomes the current primary, and then streams from the read-write
// service again. A switchover keeps standbys attached, so the target receives
// the WAL written by the former primary up to its shutdown.
//
// wasDetached is the result of the previous call: it keeps a standby detached
// until the end of the failover even if the phase of the cluster changes
// before the new primary is promoted.
func mustDetachFromUpstream(cluster *apiv1.Cluster, wasDetached bool) bool {
	targetPrimary := cluster.Status.TargetPrimary
	if targetPrimary == apiv1.PendingFailoverMarker {
		return true
	}

	return targetPrimary != "" && targetPrimary != cluster.Status.CurrentPrimary &&
		(wasDetached || cluster.Status.Phase == apiv1.PhaseFailOver)
}

// hasEmptyPrimaryConnInfo is true when the override configuration file
// detaches this standby from any upstream
func hasEmptyPrimaryConnInfo(pgData string) bool {
	content, err := os.ReadFile(path.Join(pgData, constants.PostgresqlOverrideConfigurationFile)) //nolint:gosec
	if err != nil {
		return false
	}

	detached := strings.TrimSpace(configfile.RenderPostgresConfiguration(map[string]string{"primary_conninfo": ""}))
	return slices.Contains(strings.Split(string(content), "\n"), detached)
}
