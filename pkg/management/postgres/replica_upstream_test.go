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
	apiv1 "github.com/cloudnative-pg/cloudnative-pg/api/v1"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("mustDetachFromUpstream", func() {
	DescribeTable("detaches a standby during a failover only",
		func(currentPrimary, targetPrimary, phase string, wasDetached, expected bool) {
			cluster := &apiv1.Cluster{Status: apiv1.ClusterStatus{
				CurrentPrimary: currentPrimary,
				TargetPrimary:  targetPrimary,
				Phase:          phase,
			}}
			Expect(mustDetachFromUpstream(cluster, wasDetached)).To(Equal(expected))
		},
		Entry("healthy", "pg-2", "pg-2", apiv1.PhaseHealthy, false, false),
		Entry("failover pending", "pg-2", apiv1.PendingFailoverMarker, apiv1.PhaseFailOver, false, true),
		Entry("another instance elected", "pg-2", "pg-3", apiv1.PhaseFailOver, true, true),
		Entry("elected but the pending failover was never seen", "pg-2", "pg-3", apiv1.PhaseFailOver, false, true),
		Entry("elected and the phase changed before the promotion",
			"pg-2", "pg-3", apiv1.PhaseWaitingForInstancesToBeActive, true, true),
		Entry("promoted", "pg-3", "pg-3", apiv1.PhaseFailOver, true, false),
		Entry("switchover", "pg-2", "pg-3", apiv1.PhaseSwitchover, false, false),
		Entry("no primary yet", "", "", apiv1.PhaseHealthy, false, false),
	)
})

var _ = Describe("hasEmptyPrimaryConnInfo", func() {
	It("detects a standby detached by its override configuration", func() {
		pgData := GinkgoT().TempDir()
		Expect(hasEmptyPrimaryConnInfo(pgData)).To(BeFalse())

		_, err := configurePostgresOverrideConfFile(pgData, "host=pg-rw user=streaming_replica", "_cnpg_pg_1")
		Expect(err).ToNot(HaveOccurred())
		Expect(hasEmptyPrimaryConnInfo(pgData)).To(BeFalse())

		_, err = configurePostgresOverrideConfFile(pgData, "", "_cnpg_pg_1")
		Expect(err).ToNot(HaveOccurred())
		Expect(hasEmptyPrimaryConnInfo(pgData)).To(BeTrue())
	})
})
