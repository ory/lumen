// Copyright 2026 Aeneas Rekkas
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build windows

package merkle

import (
	"io/fs"
	"syscall"
	"testing"
)

func TestIsSkippableReadErr_Windows(t *testing.T) {
	// Files held open by another process (very common under a Windows user
	// profile) surface as these errnos and must be skipped, not fatal.
	for _, errno := range []syscall.Errno{
		errorSharingViolation, // 32: file in use by another process
		errorLockViolation,    // 33: locked byte range
	} {
		err := &fs.PathError{Op: "open", Path: "x", Err: errno}
		if !isSkippableReadErr(err) {
			t.Errorf("errno %d should be skippable", int(errno))
		}
	}

	// An unrelated Windows errno must still be treated as fatal.
	corrupt := &fs.PathError{Op: "open", Path: "x", Err: syscall.Errno(1392)} // ERROR_FILE_CORRUPT
	if isSkippableReadErr(corrupt) {
		t.Error("errno 1392 (ERROR_FILE_CORRUPT) must not be skippable")
	}
}
