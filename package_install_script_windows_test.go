//go:build windows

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
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runPackageInstallScript runs package_install.ps1 in r against root, leaving
// the machine environment unchanged.
func runPackageInstallScript(t *testing.T, r scriptRunner, root string) (string, error) {
	t.Helper()
	out, err := r.invoke(t, nil, packageInstallScriptPath(t), "-GooGetRoot", root, "-SkipEnvironment")
	checkNoLanguageError(t, out)
	return out, err
}

func TestPackageInstallScriptCreatesDefaults(t *testing.T) {
	requireElevated(t)
	forEachRunner(t, smokeKinds, func(t *testing.T, r scriptRunner) {
		root := filepath.Join(t.TempDir(), "GooGet")
		g := guardMachineEnvironment(t)
		out, err := runPackageInstallScript(t, r, root)
		if err != nil {
			t.Fatalf("package_install.ps1 failed: %v\n%s", err, out)
		}
		checkOutputContains(t, root, out, "GooGet root "+root+" is ready.")
		checkCanonicalRoot(t, root)
		// -SkipEnvironment reaches install.ps1.
		g.unchanged(t)

		repos := filepath.Join(root, "repos")
		if fi, err := os.Lstat(repos); err != nil || !fi.IsDir() || isReparsePoint(t, repos) {
			t.Fatalf("package_install.ps1 didn't create the repos directory: Lstat(%q) = %v, %v", repos, fi, err)
		}
		checkEmptyDir(t, repos)

		conf := filepath.Join(root, "googet.conf")
		got, err := os.ReadFile(conf)
		if err != nil {
			t.Fatalf("package_install.ps1 didn't create googet.conf: %v", err)
		}
		for _, line := range strings.Split(string(got), "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				t.Errorf("googet.conf has the uncommented line %q, want every setting commented out", line)
			}
		}
		if !strings.Contains(string(got), "#proxyserver:") {
			t.Errorf("googet.conf = %q, want the commented default settings", got)
		}

		// Running the script again, as an upgrade does, keeps an edited
		// googet.conf.
		edited := append(got, "cachelife: 10m\r\n"...)
		if err := os.WriteFile(conf, edited, 0644); err != nil {
			t.Fatal(err)
		}
		out, err = runPackageInstallScript(t, r, root)
		if err != nil {
			t.Fatalf("package_install.ps1 failed on rerun: %v\n%s", err, out)
		}
		checkOutputContains(t, root, out, "GooGet root "+root+" is ready.")
		if after, err := os.ReadFile(conf); err != nil || !bytes.Equal(after, edited) {
			t.Errorf("googet.conf after rerun = %q (error %v), want it unchanged: %q", after, err, edited)
		}
		checkCanonicalRoot(t, root)
	})
}

func TestPackageInstallScriptLeavesConfLinkUnchanged(t *testing.T) {
	requireElevated(t)
	forEachRunner(t, smokeKinds, func(t *testing.T, r scriptRunner) {
		const contents = "proxyserver: http://proxy.example.com:3128\r\n"
		dir := t.TempDir()
		target := filepath.Join(dir, "target.conf")
		if err := os.WriteFile(target, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
		// Set up the root first, so that its entries are trusted, then add
		// the link to googet.conf.
		root := filepath.Join(dir, "GooGet")
		if out, err := runInstallScript(t, r, root); err != nil {
			t.Fatalf("install.ps1 failed: %v\n%s", err, out)
		}
		link := filepath.Join(root, "googet.conf")
		makeSymlink(t, link, target)
		before := ownerAndDACL(t, target)

		if out, err := runPackageInstallScript(t, r, root); err != nil {
			t.Fatalf("package_install.ps1 failed: %v\n%s", err, out)
		}

		if !isReparsePoint(t, link) {
			t.Errorf("package_install.ps1 replaced the googet.conf link %s", link)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != contents {
			t.Errorf("link target contents = %q (error %v), want them unchanged", got, err)
		}
		if after := ownerAndDACL(t, target); after != before {
			t.Errorf("security descriptor of %s changed:\nbefore: %s\nafter:  %s", target, before, after)
		}
	})
}

// A dangling link at googet.conf or repos counts as an existing entry, so it
// is left in place rather than followed or replaced.
func TestPackageInstallScriptLeavesDanglingLinks(t *testing.T) {
	requireElevated(t)
	forEachRunner(t, smokeKinds, func(t *testing.T, r scriptRunner) {
		dir := t.TempDir()
		root := filepath.Join(dir, "GooGet")
		if out, err := runInstallScript(t, r, root); err != nil {
			t.Fatalf("install.ps1 failed: %v\n%s", err, out)
		}
		confTarget := filepath.Join(dir, "missing.conf")
		reposTarget := filepath.Join(dir, "missing-repos")
		conf := filepath.Join(root, "googet.conf")
		repos := filepath.Join(root, "repos")
		makeSymlink(t, conf, confTarget)
		if err := os.Mkdir(reposTarget, 0755); err != nil {
			t.Fatal(err)
		}
		makeJunction(t, repos, reposTarget)
		if err := os.Remove(reposTarget); err != nil {
			t.Fatal(err)
		}

		if out, err := runPackageInstallScript(t, r, root); err != nil {
			t.Fatalf("package_install.ps1 failed: %v\n%s", err, out)
		}

		for _, link := range []string{conf, repos} {
			if !isReparsePoint(t, link) {
				t.Errorf("package_install.ps1 replaced the dangling link %s", link)
			}
		}
		for _, target := range []string{confTarget, reposTarget} {
			if _, err := os.Lstat(target); !os.IsNotExist(err) {
				t.Errorf("package_install.ps1 created %s through a dangling link (Lstat error: %v)", target, err)
			}
		}
	})
}

// package_install.ps1 passes -SkipEnvironment, or its absence, on to
// install.ps1.
func TestPackageInstallScriptEnvironment(t *testing.T) {
	requireElevated(t)
	forEachRunner(t, smokeKinds, func(t *testing.T, r scriptRunner) {
		root := filepath.Join(t.TempDir(), "GooGet")
		args, g := environmentArgs(t)
		out, err := r.invoke(t, nil, packageInstallScriptPath(t), append([]string{"-GooGetRoot", root}, args...)...)
		checkNoLanguageError(t, out)
		if err != nil {
			t.Fatalf("package_install.ps1 failed: %v\n%s", err, out)
		}
		g.installedFor(t, root)
	})
}

func TestPackageInstallScriptStopsWhenInstallFails(t *testing.T) {
	requireElevated(t)
	forEachRunner(t, smokeKinds, func(t *testing.T, r scriptRunner) {
		target := filepath.Join(t.TempDir(), "target")
		if err := os.Mkdir(target, 0755); err != nil {
			t.Fatal(err)
		}
		root := filepath.Join(t.TempDir(), "GooGet")
		makeJunction(t, root, target)

		out, err := runPackageInstallScript(t, r, root)
		if err == nil {
			t.Fatalf("package_install.ps1 succeeded for a junction root, want install.ps1's failure\n%s", out)
		}
		checkOutputContains(t, root, out, "not a regular directory")
		if strings.Contains(out, "is ready.") {
			t.Errorf("package_install.ps1 reported the root ready after install.ps1 failed:\n%s", out)
		}
		checkEmptyDir(t, target)
	})
}
