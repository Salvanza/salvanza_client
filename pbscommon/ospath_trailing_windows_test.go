//go:build windows

package pbscommon

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestHasTrailingDotOrSpace(t *testing.T) {
	for p, want := range map[string]bool{
		`C:\a\b.`: true, `C:\a.\b`: true, `C:\a \b`: true, `C:\a\b `: true, `x.`: true,
		`C:/a/b.`: true, `C:\a\...`: true,
		`C:\a\b`: false, `C:\a\.`: false, `C:\a\..`: false, `.\a`: false, `..\a`: false,
		`C:\a\.hidden`: false, `C:\a\b.c`: false, `C:\`: false, ``: false, `C:\a\`: false,
	} {
		if got := hasTrailingDotOrSpace(p); got != want {
			t.Errorf("hasTrailingDotOrSpace(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestAbsPathKeepsTrailingDot(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(func() { _ = os.RemoveAll(`\\?\` + root) })
	// A folder that really is called "notes." keeps its name.
	if err := os.Mkdir(`\\?\`+filepath.Join(root, "notes."), 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "notes.")
	if got, err := AbsPath(want); err != nil || got != want {
		t.Errorf("AbsPath existing = %q, %v; want %q", got, err, want)
	}
	if got, err := AbsPath(root + `\.\notes.\`); err != nil || got != want {
		t.Errorf("AbsPath unclean = %q, %v; want %q", got, err, want)
	}
	// No entry of that exact name: Windows' usual tidying, so a stray
	// trailing space or dot typed after a folder name still finds the folder.
	if got, err := AbsPath(root + ` `); err != nil || got != root {
		t.Errorf("AbsPath stray space = %q, %v; want %q", got, err, root)
	}
	if got, err := AbsPath(`C:\data\plain`); err != nil || got != `C:\data\plain` {
		t.Errorf("AbsPath plain = %q, %v", got, err)
	}
}

// Files and folders whose names end in a dot or a space (Linux-made) are
// backed up, with their alternate data streams, and restored by the serial and
// the parallel restore, not counted as read errors (issue 179).
func TestTrailingDotAndSpaceBackUpAndRestore(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(func() { _ = os.RemoveAll(`\\?\` + root) })
	// The backed-up folder itself ends in a dot.
	data := filepath.Join(root, "data.")
	long := func(p string) string { return `\\?\` + p }
	if err := os.MkdirAll(long(data), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	files[`dir.\inside.txt`] = "inside a folder named dir."
	files[`dir.\file.`] = "a file named file."
	files[`trail `] = "a file named trail space"
	files[`sp ace \x.txt`] = "inside a folder ending in a space"
	files[`...`] = "a file named three dots"
	files[`dir.\sub .\deep.`] = "deep"
	files[`plain.txt`] = "an ordinary file"
	files[`a.b.`] = "dotted and ending in a dot"
	files[`dir.\with-stream.`] = "file with a stream"
	for _, d := range []string{`dir.`, `sp ace `, `dir.\sub .`} {
		if err := os.MkdirAll(long(filepath.Join(data, d)), 0o755); err != nil {
			t.Fatalf("make %s: %v", d, err)
		}
	}
	for rel, content := range files {
		if err := os.WriteFile(long(filepath.Join(data, rel)), []byte(content), 0o644); err != nil {
			t.Fatalf("make %s: %v", rel, err)
		}
	}
	streamFile := `dir.\with-stream.`
	if err := os.WriteFile(long(filepath.Join(data, streamFile))+":adsname", []byte("stream content"), 0o644); err != nil {
		t.Fatalf("make stream: %v", err)
	}
	// The plain path cannot see the entry at all: this is the bug.
	if _, err := os.Lstat(filepath.Join(data, `dir.`, `file.`)); err == nil {
		t.Log("note: this Windows finds a trailing-dot name by its plain path")
	}

	// ADS read and write by the plain path.
	streams, _, err := ReadStreamsAndEAs(filepath.Join(data, streamFile))
	if err != nil {
		t.Fatalf("ReadStreamsAndEAs: %v", err)
	}
	var got *StreamEntry
	for i := range streams {
		if strings.Contains(streams[i].Name, "adsname") {
			got = &streams[i]
		}
	}
	if got == nil || string(got.Data) != "stream content" {
		t.Fatalf("stream not read from a trailing-dot name: %+v", streams)
	}
	other := filepath.Join(root, "ads-copy.")
	if err := os.WriteFile(long(other), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if w, _, err := WriteStreamsAndEAs(other, streams, nil); err != nil || w != 1 {
		t.Fatalf("WriteStreamsAndEAs = %d, %v", w, err)
	}
	if b, err := os.ReadFile(long(other) + ":adsname"); err != nil || string(b) != "stream content" {
		t.Fatalf("stream not written: %q, %v", b, err)
	}

	var out bytes.Buffer
	a := &PXARArchive{ArchiveName: "test.pxar.didx"}
	a.WriteCB = func(b []byte) error { out.Write(b); return nil }
	a.CatalogWriteCB = func(b []byte) error { return nil }
	a.Create()
	if _, err := a.WriteDir(data, "", true); err != nil {
		t.Fatal(err)
	}
	if len(a.ReadErrors) != 0 {
		t.Fatalf("trailing-dot names counted as read errors: %q", a.ReadErrors)
	}
	for _, content := range files {
		if !bytes.Contains(out.Bytes(), []byte(content)) {
			t.Errorf("%q missing from the archive; skipped: %q", content, a.SkippedFiles)
		}
	}

	entries, err := NewPXARReader(out.Bytes()).ListEntries()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Path)
	}
	sort.Strings(names)
	list := "," + strings.Join(names, ",") + ","
	for _, want := range []string{"dir.", "dir./inside.txt", "dir./file.", "trail ", "sp ace ", "sp ace /x.txt", "..."} {
		if !strings.Contains(list, ","+want+",") {
			t.Errorf("archive lists %s, want %s in it", list, want)
		}
	}

	check := func(dest, how string, ex []PXARExtractedFile) {
		for _, f := range ex {
			if f.Skipped {
				t.Errorf("%s: %s skipped: %s", how, f.Path, f.SkipReason())
			}
		}
		for rel, content := range files {
			b, err := os.ReadFile(long(filepath.Join(dest, rel)))
			if err != nil || string(b) != content {
				t.Errorf("%s: %s restored as %q, %v", how, rel, b, err)
			}
		}
		// The names on disk are exactly the archive's, not the stripped ones.
		ents, err := os.ReadDir(long(filepath.Join(dest, "dir.")))
		if err != nil {
			t.Errorf("%s: list dir.: %v", how, err)
			return
		}
		var have []string
		for _, e := range ents {
			have = append(have, e.Name())
		}
		sort.Strings(have)
		if strings.Join(have, "|") != "file.|inside.txt|sub .|with-stream." {
			t.Errorf("%s: dir. holds %q", how, have)
		}
	}
	dest := filepath.Join(root, "restored.")
	ex, err := NewPXARReader(out.Bytes()).ExtractAll(dest)
	if err != nil {
		t.Fatal(err)
	}
	check(dest, "restore", ex)

	dest2 := filepath.Join(root, "restored-parallel.")
	ex, err = NewPXARReader(out.Bytes()).ExtractWithRewriterParallel(func(p string) string {
		return filepath.Join(dest2, filepath.FromSlash(p))
	}, nil, false, 4)
	if err != nil {
		t.Fatal(err)
	}
	check(dest2, "parallel restore", ex)

	// Read back by the verify step and the restore-target check.
	sum := sha256.Sum256([]byte(files[`dir.\file.`]))
	if msg := verifyPlainFile(PXARExtractedFile{Path: filepath.Join(dest, `dir.`, `file.`), Size: uint64(len(files[`dir.\file.`])), Ext: &PXARFileExtras{SHA256: sum[:]}}); msg != "" {
		t.Errorf("verifyPlainFile: %s", msg)
	}
	if err := CheckRestoreTarget(dest, true); err != nil {
		t.Errorf("CheckRestoreTarget on a folder ending in a dot: %v", err)
	}
	if err := CheckRestoreTarget(dest, false); err == nil {
		t.Errorf("CheckRestoreTarget did not see that %s is not empty", dest)
	}
}
