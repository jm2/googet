/*
Copyright 2016 Google Inc. All Rights Reserved.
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
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeLogs creates each named file under dir with its name as content, so
// tests can tell after rotation which file ended up where. The live log is
// padded to exactly live bytes.
func writeLogs(t *testing.T, dir string, live int64, names ...string) {
	t.Helper()
	for _, n := range names {
		content := []byte(n)
		if n == "googet.log" {
			if live < int64(len(content)) {
				t.Fatalf("live log size %d is shorter than its name", live)
			}
			content = append(content, make([]byte, live-int64(len(content)))...)
		}
		if err := os.WriteFile(filepath.Join(dir, n), content, 0644); err != nil {
			t.Fatalf("writing %s: %v", n, err)
		}
	}
}

// logState maps each file in dir to the name it was created with, as written
// by writeLogs.
func logState(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	got := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("reading %s: %v", e.Name(), err)
		}
		got[e.Name()] = strings.TrimRight(string(b), "\x00")
	}
	return got
}

// checkLiveLog fails the test unless the live log in dir still holds all
// size bytes it was written with.
func checkLiveLog(t *testing.T, dir string, size int64) {
	t.Helper()
	fi, err := os.Stat(filepath.Join(dir, "googet.log"))
	if err != nil {
		t.Fatalf("live log: %v", err)
	}
	if fi.Size() != size {
		t.Errorf("live log size = %d, want %d", fi.Size(), size)
	}
}

// spyRotate wraps rotateRename for the rest of the test. It records every
// call and fails the ones fail selects. fail gets the base names of the
// source and destination.
func spyRotate(t *testing.T, fail func(src, dst string) bool) *[]string {
	t.Helper()
	oldRename := rotateRename
	t.Cleanup(func() { rotateRename = oldRename })
	var calls []string
	rotateRename = func(src, dst string) error {
		calls = append(calls, filepath.Base(src)+" -> "+filepath.Base(dst))
		if fail != nil && fail(filepath.Base(src), filepath.Base(dst)) {
			return &os.LinkError{Op: "rename", Old: src, New: dst, Err: errors.New("file is locked")}
		}
		return oldRename(src, dst)
	}
	return &calls
}

// cantMove returns a fail function for spyRotate under which name can't be
// moved but can be replaced, as for a file held open on POSIX.
func cantMove(name string) func(src, dst string) bool {
	return func(src, dst string) bool { return src == name }
}

// lockedOnWindows returns a fail function for spyRotate that models a file
// locked on Windows: it can't be moved or replaced by a rename.
func lockedOnWindows(name string) func(src, dst string) bool {
	return func(src, dst string) bool { return src == name || dst == name }
}

func TestRotatedLogName(t *testing.T) {
	for n, want := range map[int]string{0: "g.log.old", 1: "g.log.old", 2: "g.log.old.2", 5: "g.log.old.5"} {
		if got := rotatedLogName("g.log", n); got != want {
			t.Errorf("rotatedLogName(g.log, %d) = %q, want %q", n, got, want)
		}
	}
}

func TestRotatedLogPattern(t *testing.T) {
	const name = "googet.log"
	pattern := rotatedLogPattern(name)
	if pattern != "googet.log.old*" {
		t.Errorf("rotatedLogPattern(%q) = %q, want %q", name, pattern, "googet.log.old*")
	}
	// Generations beyond logKeep, such as those left after logKeep is
	// lowered, are rotated logs too.
	for gen := 1; gen <= logKeep+1; gen++ {
		gn := rotatedLogName(name, gen)
		if ok, err := filepath.Match(pattern, gn); err != nil || !ok {
			t.Errorf("filepath.Match(%q, %q) = %v, %v, want true, nil", pattern, gn, ok, err)
		}
	}
	if ok, err := filepath.Match(pattern, name); err != nil || ok {
		t.Errorf("filepath.Match(%q, %q) = %v, %v, want false, nil", pattern, name, ok, err)
	}
}

func TestRotateLog(t *testing.T) {
	const maxSize = 1024
	for _, tc := range []struct {
		desc      string
		live      int64
		files     []string
		want      map[string]string // File name to original name.
		wantCalls int
	}{
		{
			desc:  "one byte below the cap",
			live:  maxSize - 1,
			files: []string{"googet.log", "googet.log.old"},
			want:  map[string]string{"googet.log": "googet.log", "googet.log.old": "googet.log.old"},
		},
		{
			desc:      "at the cap with no old logs",
			live:      maxSize,
			files:     []string{"googet.log"},
			want:      map[string]string{"googet.log.old": "googet.log"},
			wantCalls: 1,
		},
		{
			// A legacy .old written by an older googet becomes generation 2.
			desc:      "legacy old log only",
			live:      maxSize,
			files:     []string{"googet.log", "googet.log.old"},
			want:      map[string]string{"googet.log.old": "googet.log", "googet.log.old.2": "googet.log.old"},
			wantCalls: 2,
		},
		{
			// Only when every slot is full is the oldest generation
			// replaced.
			desc:  "all slots full",
			live:  maxSize,
			files: []string{"googet.log", "googet.log.old", "googet.log.old.2", "googet.log.old.3"},
			want: map[string]string{
				"googet.log.old":   "googet.log",
				"googet.log.old.2": "googet.log.old",
				"googet.log.old.3": "googet.log.old.2",
			},
			wantCalls: 3,
		},
		{
			desc:  "gap at the oldest slot",
			live:  maxSize,
			files: []string{"googet.log", "googet.log.old", "googet.log.old.2"},
			want: map[string]string{
				"googet.log.old":   "googet.log",
				"googet.log.old.2": "googet.log.old",
				"googet.log.old.3": "googet.log.old.2",
			},
			wantCalls: 3,
		},
		{
			// The gap is filled and the generations above it stay.
			desc:  "gap at a middle slot",
			live:  maxSize,
			files: []string{"googet.log", "googet.log.old", "googet.log.old.3"},
			want: map[string]string{
				"googet.log.old":   "googet.log",
				"googet.log.old.2": "googet.log.old",
				"googet.log.old.3": "googet.log.old.3",
			},
			wantCalls: 2,
		},
		{
			// Generations beyond keep, such as after keep is lowered, are
			// left alone rather than counted.
			desc:  "generation beyond keep",
			live:  maxSize,
			files: []string{"googet.log", "googet.log.old", "googet.log.old.4"},
			want: map[string]string{
				"googet.log.old":   "googet.log",
				"googet.log.old.2": "googet.log.old",
				"googet.log.old.4": "googet.log.old.4",
			},
			wantCalls: 2,
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			calls := spyRotate(t, nil)
			dir := t.TempDir()
			writeLogs(t, dir, tc.live, tc.files...)
			if err := rotateLog(filepath.Join(dir, "googet.log"), maxSize, 3); err != nil {
				t.Errorf("rotateLog() = %v, want nil", err)
			}
			if got := logState(t, dir); !maps.Equal(got, tc.want) {
				t.Errorf("after rotateLog() files = %v, want %v", got, tc.want)
			}
			if len(*calls) != tc.wantCalls {
				t.Errorf("rotateLog() made renames %q, want %d", *calls, tc.wantCalls)
			}
		})
	}

	t.Run("hole at .3 with five slots keeps .4 and .5", func(t *testing.T) {
		calls := spyRotate(t, nil)
		dir := t.TempDir()
		writeLogs(t, dir, maxSize, "googet.log", "googet.log.old", "googet.log.old.2", "googet.log.old.4", "googet.log.old.5")
		if err := rotateLog(filepath.Join(dir, "googet.log"), maxSize, logKeep); err != nil {
			t.Errorf("rotateLog() = %v, want nil", err)
		}
		want := map[string]string{
			"googet.log.old":   "googet.log",
			"googet.log.old.2": "googet.log.old",
			"googet.log.old.3": "googet.log.old.2",
			"googet.log.old.4": "googet.log.old.4",
			"googet.log.old.5": "googet.log.old.5",
		}
		if got := logState(t, dir); !maps.Equal(got, want) {
			t.Errorf("after rotateLog() files = %v, want %v", got, want)
		}
		if len(*calls) != 3 {
			t.Errorf("rotateLog() made renames %q, want 3", *calls)
		}
	})

	t.Run("missing live log does nothing", func(t *testing.T) {
		calls := spyRotate(t, nil)
		dir := t.TempDir()
		if err := rotateLog(filepath.Join(dir, "googet.log"), maxSize, logKeep); err != nil {
			t.Errorf("rotateLog() = %v, want nil", err)
		}
		if len(*calls) != 0 {
			t.Errorf("rotateLog() made renames %q, want none", *calls)
		}
	})

	t.Run("keep below one clamps to one", func(t *testing.T) {
		calls := spyRotate(t, nil)
		dir := t.TempDir()
		writeLogs(t, dir, maxSize, "googet.log", "googet.log.old")
		if err := rotateLog(filepath.Join(dir, "googet.log"), maxSize, 0); err != nil {
			t.Errorf("rotateLog() = %v, want nil", err)
		}
		want := map[string]string{"googet.log.old": "googet.log"}
		if got := logState(t, dir); !maps.Equal(got, want) {
			t.Errorf("after rotateLog() files = %v, want %v", got, want)
		}
		if len(*calls) != 1 {
			t.Errorf("rotateLog() made renames %q, want 1", *calls)
		}
	})
}

// TestRotateLogBestEffort checks that a file that can't be moved stops
// rotation with a warning, never an error that stops googet, and that no
// generation that hasn't moved is overwritten.
func TestRotateLogBestEffort(t *testing.T) {
	const maxSize = 1024
	full := []string{"googet.log", "googet.log.old", "googet.log.old.2", "googet.log.old.3"}
	unchanged := map[string]string{
		"googet.log":       "googet.log",
		"googet.log.old":   "googet.log.old",
		"googet.log.old.2": "googet.log.old.2",
		"googet.log.old.3": "googet.log.old.3",
	}
	for _, tc := range []struct {
		desc  string
		files []string
		fail  func(src, dst string) bool
		want  map[string]string
	}{
		{
			// The oldest generation isn't replaced, since .old.2 can't move
			// onto it.
			desc:  "middle generation can't be moved",
			files: full,
			fail:  cantMove("googet.log.old.2"),
			want:  unchanged,
		},
		{
			desc:  "middle generation locked on Windows",
			files: full,
			fail:  lockedOnWindows("googet.log.old.2"),
			want:  unchanged,
		},
		{
			desc:  "middle generation locked with a gap at the oldest slot",
			files: full[:3],
			fail:  lockedOnWindows("googet.log.old.2"),
			want: map[string]string{
				"googet.log":       "googet.log",
				"googet.log.old":   "googet.log.old",
				"googet.log.old.2": "googet.log.old.2",
			},
		},
		{
			desc:  "oldest generation locked on Windows",
			files: full,
			fail:  lockedOnWindows("googet.log.old.3"),
			want:  unchanged,
		},
		{
			// Every slot was full, so the oldest generation went as .old.2
			// moved onto it. .old stays, so the live log isn't rotated.
			desc:  "newest generation can't be moved",
			files: full,
			fail:  cantMove("googet.log.old"),
			want: map[string]string{
				"googet.log":       "googet.log",
				"googet.log.old":   "googet.log.old",
				"googet.log.old.3": "googet.log.old.2",
			},
		},
		{
			desc:  "live log locked",
			files: full,
			fail:  lockedOnWindows("googet.log"),
			want: map[string]string{
				"googet.log":       "googet.log",
				"googet.log.old.2": "googet.log.old",
				"googet.log.old.3": "googet.log.old.2",
			},
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			spyRotate(t, tc.fail)
			dir := t.TempDir()
			writeLogs(t, dir, maxSize, tc.files...)
			if err := rotateLog(filepath.Join(dir, "googet.log"), maxSize, 3); err == nil {
				t.Error("rotateLog() = nil, want a warning")
			}
			if got := logState(t, dir); !maps.Equal(got, tc.want) {
				t.Errorf("after rotateLog() files = %v, want %v", got, tc.want)
			}
			checkLiveLog(t, dir, maxSize)
		})
	}

	t.Run("oldest generation is a non-empty directory", func(t *testing.T) {
		dir := t.TempDir()
		writeLogs(t, dir, maxSize, full[:3]...)
		if err := os.MkdirAll(filepath.Join(dir, "googet.log.old.3", "x"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := rotateLog(filepath.Join(dir, "googet.log"), maxSize, 3); err == nil {
			t.Error("rotateLog() = nil, want a warning")
		}
		for _, n := range full[:3] {
			b, err := os.ReadFile(filepath.Join(dir, n))
			if err != nil {
				t.Fatalf("after rotateLog(): %v", err)
			}
			if got := strings.TrimRight(string(b), "\x00"); got != n {
				t.Errorf("after rotateLog() %s holds %q, want %q", n, got, n)
			}
		}
		checkLiveLog(t, dir, maxSize)
	})
}

// TestRotateLogLockedGenerationKeepsHistory runs rotation repeatedly while
// one generation stays locked, as by a log shipper on Windows. The first run
// replaces the oldest generation, since every slot is full, and stops at the
// locked one. Later runs find the gap above it and change nothing, so no more
// history is lost.
func TestRotateLogLockedGenerationKeepsHistory(t *testing.T) {
	const maxSize = 1024
	spyRotate(t, lockedOnWindows("googet.log.old.2"))
	dir := t.TempDir()
	files := []string{"googet.log"}
	for gen := 1; gen <= logKeep; gen++ {
		files = append(files, filepath.Base(rotatedLogName("googet.log", gen)))
	}
	writeLogs(t, dir, maxSize, files...)
	want := map[string]string{
		"googet.log":       "googet.log",
		"googet.log.old":   "googet.log.old",
		"googet.log.old.2": "googet.log.old.2",
		"googet.log.old.4": "googet.log.old.3",
		"googet.log.old.5": "googet.log.old.4",
	}
	for run := 1; run <= logKeep; run++ {
		t.Run(fmt.Sprintf("run %d", run), func(t *testing.T) {
			if err := rotateLog(filepath.Join(dir, "googet.log"), maxSize, logKeep); err == nil {
				t.Error("rotateLog() = nil, want a warning for the locked generation")
			}
			if got := logState(t, dir); !maps.Equal(got, want) {
				t.Errorf("after rotateLog() files = %v, want %v", got, want)
			}
			checkLiveLog(t, dir, maxSize)
		})
	}
}

func TestWantProgress(t *testing.T) {
	for _, tc := range []struct {
		desc                            string
		conf, flagSet, flagVal, verbose bool
		want                            bool
	}{
		{desc: "defaults", conf: true, want: true},
		{desc: "config off", conf: false, want: false},
		{desc: "flag off overrides config on", conf: true, flagSet: true, flagVal: false, want: false},
		{desc: "flag on overrides config off", conf: false, flagSet: true, flagVal: true, want: true},
		{desc: "unset flag value is ignored", conf: false, flagSet: false, flagVal: true, want: false},
		{desc: "verbose disables", conf: true, verbose: true, want: false},
		{desc: "verbose beats explicit flag on", conf: true, flagSet: true, flagVal: true, verbose: true, want: false},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			if got := wantProgress(tc.conf, tc.flagSet, tc.flagVal, tc.verbose); got != tc.want {
				t.Errorf("wantProgress(conf=%v, flagSet=%v, flagVal=%v, verbose=%v) = %v, want %v",
					tc.conf, tc.flagSet, tc.flagVal, tc.verbose, got, tc.want)
			}
		})
	}
}
