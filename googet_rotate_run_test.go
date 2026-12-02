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
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/googet/v2/system"
)

// TestRunLogsRotationWarningAndSucceeds verifies that run() logs a warning and
// still succeeds, without truncating the live log, when log rotation cannot
// replace the oldest generation.
func TestRunLogsRotationWarningAndSucceeds(t *testing.T) {
	const rootEnv = "GOOGET_ROTATE_RUN_ROOT"
	if root := os.Getenv(rootEnv); root != "" {
		os.Args = []string{"googet", "-root=" + root, "-system_log=false", "clean"}
		os.Exit(run(context.Background()))
	}

	if err := system.IsAdmin(); err != nil {
		t.Skipf("skipping locked googet run test without elevation: %v", err)
	}

	root := t.TempDir()
	logPath := filepath.Join(root, "googet.log")
	f, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(logSize); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	// Fill generations 1..logKeep-1 and place a non-empty directory at the
	// oldest slot so renaming generation logKeep-1 over it fails on every OS.
	for gen := 1; gen < logKeep; gen++ {
		name := rotatedLogName(logPath, gen)
		if err := os.WriteFile(name, []byte(filepath.Base(name)), 0644); err != nil {
			t.Fatal(err)
		}
	}
	oldest := rotatedLogName(logPath, logKeep)
	if err := os.MkdirAll(filepath.Join(oldest, "blocker"), 0755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestRunLogsRotationWarningAndSucceeds$")
	cmd.Env = append(os.Environ(), rootEnv+"="+root, "GORACE=atexit_sleep_ms=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("googet clean failed when log rotation failed: %v\noutput:\n%s", err, out)
	}

	fi, err := os.Stat(logPath)
	if err != nil {
		t.Fatalf("live log missing after failed rotation: %v", err)
	}
	if fi.Size() <= logSize {
		t.Fatalf("live log size = %d, want > %d (appended, not truncated)", fi.Size(), logSize)
	}
	// Read only the appended tail past logSize to avoid allocating 25 MiB.
	lf, err := os.Open(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer lf.Close()
	if _, err := lf.Seek(logSize, 0); err != nil {
		t.Fatal(err)
	}
	tail := make([]byte, fi.Size()-logSize)
	if _, err := lf.Read(tail); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tail), "Log rotation:") {
		t.Errorf("appended googet.log tail = %q, want a Log rotation warning", string(tail))
	}
	// Earlier generations must remain intact.
	for gen := 1; gen < logKeep; gen++ {
		name := rotatedLogName(logPath, gen)
		b, err := os.ReadFile(name)
		if err != nil || string(b) != filepath.Base(name) {
			t.Errorf("%s holds %q (err=%v), want %q", name, string(b), err, filepath.Base(name))
		}
	}
}
