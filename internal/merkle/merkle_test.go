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

package merkle

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildTree_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	tree, err := BuildTree(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tree.RootHash == "" {
		t.Fatal("expected non-empty root hash for empty dir")
	}
	if len(tree.Files) != 0 {
		t.Fatalf("expected 0 files, got %d", len(tree.Files))
	}
}

func TestBuildTree_SingleFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "main.go", "package main\n")

	tree, err := BuildTree(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(tree.Files))
	}
	if _, ok := tree.Files["main.go"]; !ok {
		t.Fatal("expected main.go in files map")
	}
}

func TestBuildTree_SkipsGitAndVendor(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "main.go", "package main\n")
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, ".git/config", "git config")
	if err := os.MkdirAll(filepath.Join(dir, "vendor"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "vendor/lib.go", "package lib\n")
	if err := os.MkdirAll(filepath.Join(dir, "testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "testdata/fixture.go", "package testdata\n")

	tree, err := BuildTree(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Files) != 1 {
		t.Fatalf("expected 1 file (main.go only), got %d: %v", len(tree.Files), tree.Files)
	}
}

func TestDiff_NoChanges(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "main.go", "package main\n")

	old, _ := BuildTree(dir, nil)
	cur, _ := BuildTree(dir, nil)
	added, removed, modified := Diff(old, cur)
	if len(added)+len(removed)+len(modified) != 0 {
		t.Fatal("expected no changes")
	}
}

func TestDiff_DetectsModifiedFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "main.go", "package main\n")
	old, _ := BuildTree(dir, nil)

	writeFile(t, dir, "main.go", "package main\n\nfunc Hello() {}\n")
	cur, _ := BuildTree(dir, nil)

	added, removed, modified := Diff(old, cur)
	if len(modified) != 1 || modified[0] != "main.go" {
		t.Fatalf("expected modified=[main.go], got added=%v removed=%v modified=%v", added, removed, modified)
	}
}

func TestDiff_DetectsAddedAndRemovedFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.go", "package a\n")
	writeFile(t, dir, "b.go", "package b\n")
	old, _ := BuildTree(dir, nil)

	_ = os.Remove(filepath.Join(dir, "b.go"))
	writeFile(t, dir, "c.go", "package c\n")
	cur, _ := BuildTree(dir, nil)

	added, removed, _ := Diff(old, cur)
	if len(added) != 1 || added[0] != "c.go" {
		t.Fatalf("expected added=[c.go], got %v", added)
	}
	if len(removed) != 1 || removed[0] != "b.go" {
		t.Fatalf("expected removed=[b.go], got %v", removed)
	}
}

func TestBuildTree_OnlyGoFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "main.go", "package main\n")
	writeFile(t, dir, "readme.md", "# readme\n")
	writeFile(t, dir, "data.json", "{}\n")

	tree, err := BuildTree(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Files) != 1 {
		t.Fatalf("expected 1 .go file, got %d: %v", len(tree.Files), tree.Files)
	}
}

func TestBuildTree_ParallelMatchesSerial(t *testing.T) {
	dir := t.TempDir()
	for i := range 20 {
		content := fmt.Sprintf("package main\n\nfunc F%d() {}\n", i)
		path := filepath.Join(dir, fmt.Sprintf("f%d.go", i))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tree1, err := BuildTree(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	tree2, err := BuildTree(dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	if tree1.RootHash != tree2.RootHash {
		t.Fatalf("two runs produced different root hashes: %s vs %s", tree1.RootHash, tree2.RootHash)
	}
	if len(tree1.Files) != 20 {
		t.Fatalf("expected 20 files, got %d", len(tree1.Files))
	}
}

func TestCollectFilePaths_SkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	realFile := filepath.Join(dir, "real.go")
	if err := os.WriteFile(realFile, []byte("package p"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkFile := filepath.Join(dir, "link.go")
	if err := os.Symlink(realFile, linkFile); err != nil {
		t.Skip("symlinks not supported:", err)
	}

	paths, err := collectFilePaths(dir, DefaultSkip)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if filepath.Base(p) == "link.go" {
			t.Errorf("symlink should be skipped, got: %v", paths)
		}
	}
}

func TestCollectFilePaths_SkipsLargeFiles(t *testing.T) {
	dir := t.TempDir()
	largeFile := filepath.Join(dir, "large.go")
	data := make([]byte, 11*1024*1024)
	if err := os.WriteFile(largeFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	smallFile := filepath.Join(dir, "small.go")
	if err := os.WriteFile(smallFile, []byte("package p"), 0o644); err != nil {
		t.Fatal(err)
	}

	paths, err := collectFilePaths(dir, DefaultSkip)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if filepath.Base(p) == "large.go" {
			t.Errorf("large file should be skipped, got: %v", paths)
		}
	}
	found := false
	for _, p := range paths {
		if filepath.Base(p) == "small.go" {
			found = true
		}
	}
	if !found {
		t.Error("small.go should be included")
	}
}

func TestBuildTree_SkipsPermissionDeniedFile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root bypasses file permission checks")
	}
	dir := t.TempDir()
	writeFile(t, dir, "accessible.go", "package main\n")
	writeFile(t, dir, "secret.go", "package main\n")
	if err := os.Chmod(filepath.Join(dir, "secret.go"), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "secret.go"), 0o644) })

	tree, err := BuildTree(dir, nil)
	if err != nil {
		t.Fatalf("expected no error for permission-denied file, got: %v", err)
	}
	if _, ok := tree.Files["accessible.go"]; !ok {
		t.Error("expected accessible.go in tree")
	}
	if _, ok := tree.Files["secret.go"]; ok {
		t.Error("expected secret.go to be skipped")
	}
}

func TestBuildTree_MissingRoot(t *testing.T) {
	if _, err := BuildTree(filepath.Join(t.TempDir(), "missing"), nil); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing root: got %v, want fs.ErrNotExist", err)
	}
}

func TestIsSkippableReadErr(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"permission", &fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}, true},
		{"not-exist", &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist}, true},
		{"wrapped not-exist", fmt.Errorf("read x: %w", fs.ErrNotExist), true},
		{"wrapped permission", fmt.Errorf("read x: %w", fs.ErrPermission), true},
		{"generic", errors.New("disk on fire"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isSkippableReadErr(tc.err); got != tc.want {
				t.Errorf("isSkippableReadErr(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// TestHashFilesInParallel_SkipsVanishedFile exercises the read phase directly:
// a path that was collected during the walk but no longer exists when hashed
// (a TOCTOU race, common for temp/cache files) must be skipped, not abort the
// whole build. Cross-platform: os.ReadFile of a missing path yields
// fs.ErrNotExist on every OS.
func TestHashFilesInParallel_SkipsVanishedFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "present.go", "package main\n")

	tree, err := hashFilesInParallel(dir, []string{"present.go", "ghost.go"})
	if err != nil {
		t.Fatalf("vanished file should be skipped, got: %v", err)
	}
	if _, ok := tree.Files["present.go"]; !ok {
		t.Error("expected present.go in tree")
	}
	if _, ok := tree.Files["ghost.go"]; ok {
		t.Error("expected ghost.go (vanished) to be skipped")
	}
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	abs := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
