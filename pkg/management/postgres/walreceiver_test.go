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
	"errors"
	"regexp"
	"syscall"

	"github.com/DATA-DOG/go-sqlmock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("WAL receiver termination", func() {
	var signals []int

	BeforeEach(func() {
		signals = nil
		original := killProcess
		killProcess = func(pid int, sig syscall.Signal) error {
			Expect(sig).To(Equal(syscall.SIGTERM))
			signals = append(signals, pid)
			return nil
		}
		DeferCleanup(func() { killProcess = original })
	})

	It("returns the PID of a WAL receiver matching the condition", func() {
		db, mock, err := sqlmock.New()
		Expect(err).ToNot(HaveOccurred())
		mock.ExpectQuery(regexp.QuoteMeta(
			"FROM pg_catalog.pg_stat_activity WHERE backend_type = 'walreceiver' AND 1 = 1")).
			WillReturnRows(sqlmock.NewRows([]string{"pid"}).AddRow(42))

		Expect(queryWALReceiverPID(db, "1 = 1")).To(Equal(42))
		Expect(mock.ExpectationsWereMet()).To(Succeed())
	})

	It("returns 0 when there is no matching WAL receiver", func() {
		db, mock, err := sqlmock.New()
		Expect(err).ToNot(HaveOccurred())
		mock.ExpectQuery("walreceiver").WillReturnRows(sqlmock.NewRows([]string{"pid"}))

		Expect(queryWALReceiverPID(db, "1 = 1")).To(BeZero())
		Expect(mock.ExpectationsWereMet()).To(Succeed())
	})

	It("ignores a process that already exited", func() {
		killProcess = func(int, syscall.Signal) error { return syscall.ESRCH }
		Expect(terminateProcess(42)).To(Succeed())
	})

	It("reports a failure to signal the process", func() {
		killProcess = func(int, syscall.Signal) error { return syscall.EPERM }
		Expect(errors.Is(terminateProcess(42), syscall.EPERM)).To(BeTrue())
	})
})
