/*
Copyright 2026 Google Inc. All Rights Reserved.
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at
    http://www.apache.org/licenses/LICENSE-2.0
Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package system

import (
	"errors"
	"fmt"
	"strings"
)

const uninstallDisplayNamePrefix = "GooGet - "

var (
	errUninstallValueNotExist       = errors.New("value does not exist")
	errUninstallValueUnexpectedType = errors.New("unexpected registry value type")
)

// uninstallEntryAction is what addUninstallEntry or RemoveUninstallEntry
// should do with a Windows uninstall registry key.
type uninstallEntryAction int

const (
	// uninstallActionProceed writes the entry on add or deletes it on remove.
	uninstallActionProceed uninstallEntryAction = iota
	// uninstallActionKeep leaves an entry owned by another package intact.
	uninstallActionKeep
)

// uninstallEntryOwner extracts the exact package name from a GooGet uninstall
// DisplayName ("GooGet - <name>"). Matching is case-sensitive on both the
// prefix and the returned package name.
func uninstallEntryOwner(displayName string) (string, bool) {
	name, ok := strings.CutPrefix(displayName, uninstallDisplayNamePrefix)
	if !ok || strings.TrimSpace(name) == "" {
		return "", false
	}
	return name, true
}

// addEntryAction decides whether addUninstallEntry for pkg should overwrite an
// existing uninstall registry key or leave it intact. When existed is true and
// DisplayName names a different GooGet package (case-sensitively), it returns
// uninstallActionKeep so case-colliding packages do not clobber each other.
// Missing, non-string, foreign-format, or unreadable DisplayName values keep
// the existing overwrite behavior with a diagnostic reason.
func addEntryAction(pkg string, existed bool, displayName string, readErr error) (action uninstallEntryAction, owner, reason string) {
	if !existed {
		return uninstallActionProceed, "", ""
	}
	if readErr != nil {
		switch {
		case errors.Is(readErr, errUninstallValueNotExist):
			return uninstallActionProceed, "", "existing uninstall entry has no DisplayName; overwriting"
		case errors.Is(readErr, errUninstallValueUnexpectedType):
			return uninstallActionProceed, "", "existing uninstall entry has a non-string DisplayName; overwriting"
		default:
			return uninstallActionProceed, "", fmt.Sprintf("could not read DisplayName from existing uninstall entry (%v); overwriting", readErr)
		}
	}
	owner, ok := uninstallEntryOwner(displayName)
	if !ok {
		return uninstallActionProceed, "", fmt.Sprintf("existing uninstall entry has unrecognized DisplayName %q; overwriting", displayName)
	}
	if owner != pkg {
		return uninstallActionKeep, owner, fmt.Sprintf("belongs to package %q", owner)
	}
	return uninstallActionProceed, owner, ""
}

// removeEntryAction decides whether RemoveUninstallEntry for pkg should delete
// an existing uninstall registry key or leave it intact. When DisplayName names
// a different GooGet package (case-sensitively), it returns
// uninstallActionKeep so removing one package does not delete a
// case-colliding package's entry. Missing, non-string, foreign-format, or
// unreadable DisplayName values keep the existing delete behavior with a
// diagnostic reason.
func removeEntryAction(pkg, displayName string, readErr error) (action uninstallEntryAction, owner, reason string) {
	if readErr != nil {
		switch {
		case errors.Is(readErr, errUninstallValueNotExist):
			return uninstallActionProceed, "", "uninstall entry has no DisplayName; removing"
		case errors.Is(readErr, errUninstallValueUnexpectedType):
			return uninstallActionProceed, "", "uninstall entry has a non-string DisplayName; removing"
		default:
			return uninstallActionProceed, "", fmt.Sprintf("could not read DisplayName from uninstall entry (%v); removing", readErr)
		}
	}
	owner, ok := uninstallEntryOwner(displayName)
	if !ok {
		return uninstallActionProceed, "", fmt.Sprintf("uninstall entry has unrecognized DisplayName %q; removing", displayName)
	}
	if owner != pkg {
		return uninstallActionKeep, owner, fmt.Sprintf("belongs to package %q", owner)
	}
	return uninstallActionProceed, owner, ""
}
