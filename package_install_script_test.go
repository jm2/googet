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

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// packageInstallScriptPath returns the absolute path of package_install.ps1,
// the googet package's install script.
func packageInstallScriptPath(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs("package_install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPackageInstallScriptLanguageGuard(t *testing.T) {
	forEachRunner(t, []runnerKind{fullCommand}, func(t *testing.T, r scriptRunner) {
		if violations := languageGuardViolations(t, r, packageInstallScriptPath(t)); len(violations) != 0 {
			t.Errorf("package_install.ps1 uses constructs that ConstrainedLanguage may block:\n%s", strings.Join(violations, "\n"))
		}
	})
}
