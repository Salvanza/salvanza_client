package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The folder browser renames only a folder it made: any other is refused
// with the page's sentence and left where it is; a folder made here may be
// renamed again under its new name, never under its old one.
func TestRenameOnlyMadeFolders(t *testing.T) {
	a := &App{}
	dir := t.TempDir()
	admin := webActor("admin")

	other := filepath.Join(dir, "Not made here")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := a.renameFolderFor(admin, other, "x")
	if !errors.Is(err, errNotMadeHere) || err.Error() != "Only a folder made in this folder browser can be renamed here." {
		t.Errorf("a folder not made here: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("the folder moved: %v", err)
	}
	// The desktop app's own call is held to the same rule.
	if _, err := a.RenameFolder(other, "x"); !errors.Is(err, errNotMadeHere) {
		t.Errorf("RenameFolder: %v", err)
	}

	made, err := a.createFolderFor(admin, dir, "New folder")
	if err != nil {
		t.Fatal(err)
	}
	first, err := a.renameFolderFor(admin, made.Path, "First")
	if err != nil || !first.Made {
		t.Fatalf("rename of a made folder %+v %v", first, err)
	}
	if a.made.has(made.Path) || !a.made.has(first.Path) {
		t.Errorf("record not moved: old %v new %v", a.made.has(made.Path), a.made.has(first.Path))
	}
	// Again, as F2 a moment later.
	second, err := a.renameFolderFor(admin, first.Path, "Second")
	if err != nil {
		t.Fatalf("second rename: %v", err)
	}
	// A folder put at the old name since is not the one made here.
	if err := os.Mkdir(first.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.renameFolderFor(admin, first.Path, "Third"); !errors.Is(err, errNotMadeHere) {
		t.Errorf("the old name renamed: %v", err)
	}

	// Where names ignore case, the record does too.
	if foldsCase {
		if !a.made.has(strings.ToUpper(second.Path)) {
			t.Error("the record minds case")
		}
	}

	// A folder made inside a made folder moves with it on the record.
	inner, err := a.createFolderFor(admin, second.Path, "Inner")
	if err != nil {
		t.Fatal(err)
	}
	outer, err := a.renameFolderFor(admin, second.Path, "Outer")
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(outer.Path, "Inner")
	if a.made.has(inner.Path) || !a.made.has(moved) {
		t.Errorf("inner folder not moved on the record")
	}
	if _, err := a.renameFolderFor(admin, moved, "Inner 2"); err != nil {
		t.Errorf("inner rename: %v", err)
	}

	// The listing marks the made folders, and no other.
	list, err := a.listDirectoryFor(admin, dir)
	if err != nil {
		t.Fatal(err)
	}
	marks := map[string]bool{}
	for _, e := range list {
		marks[e.Name] = e.Made
	}
	if !marks["Outer"] || marks["Not made here"] || marks["First"] {
		t.Errorf("made marks %v", marks)
	}
}

// The record keeps the newest madeFolderCap folders.
func TestMadeFoldersCap(t *testing.T) {
	var m madeFolders
	root := filepath.Join(t.TempDir(), "r")
	for i := 0; i < madeFolderCap+5; i++ {
		m.add(filepath.Join(root, fmt.Sprint(i)))
	}
	if len(m.paths) != madeFolderCap || len(m.order) != madeFolderCap {
		t.Fatalf("kept %d / %d", len(m.paths), len(m.order))
	}
	if m.has(filepath.Join(root, "0")) || m.has(filepath.Join(root, "4")) {
		t.Error("the oldest kept")
	}
	if !m.has(filepath.Join(root, "5")) || !m.has(filepath.Join(root, fmt.Sprint(madeFolderCap+4))) {
		t.Error("a newer one let go")
	}
	// Made again: one entry, the newest.
	m.add(filepath.Join(root, "5"))
	if len(m.order) != madeFolderCap || m.order[len(m.order)-1] != madeFolderKey(filepath.Join(root, "5")) {
		t.Error("made again not moved to the newest")
	}
}

// A rename onto the name of a stale entry leaves one entry for it.
func TestMadeFoldersRenameOverStale(t *testing.T) {
	var m madeFolders
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	m.add(a)
	m.add(b)
	m.renamed(a, b)
	if len(m.order) != 1 || len(m.paths) != 1 || !m.has(b) || m.has(a) {
		t.Errorf("order %v paths %v", m.order, m.paths)
	}
	m.renamed(filepath.Join(root, "unknown"), a) // not on the record: nothing
	if len(m.order) != 1 || m.has(a) {
		t.Errorf("an unknown folder moved the record: %v", m.order)
	}
}
