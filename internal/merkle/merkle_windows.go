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
	"errors"
	"syscall"
)

// Windows system error codes for a file that another process holds open.
// Defined locally because Go's syscall package does not export them (they
// otherwise live in golang.org/x/sys/windows). Values per Microsoft's
// documented System Error Codes.
const (
	errorSharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	errorLockViolation    = syscall.Errno(33) // ERROR_LOCK_VIOLATION
)

// isPlatformSkippableErr reports Windows-specific transient file errors that
// must not abort a tree build: a file held open by another process
// (ERROR_SHARING_VIOLATION) or with a locked byte range (ERROR_LOCK_VIOLATION).
// These are common for machine-managed files under a user profile — browser
// and editor state, telemetry, and lock files such as Adobe's
// "com.adobe.dunamis" — and Go does not classify them as permission errors, so
// without this a single locked file would fail the entire index.
func isPlatformSkippableErr(err error) bool {
	return errors.Is(err, errorSharingViolation) ||
		errors.Is(err, errorLockViolation)
}
