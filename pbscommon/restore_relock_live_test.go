//go:build darwin || freebsd || netbsd || solaris

package pbscommon

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestFolderProtectionRelock restores into an existing target folder that is
// protected against changes (uchg on macOS and the BSDs, immutable on
// Solaris, where only root sets it), and over protected folders in it. The
// extraction has to lift the protection to write into them; afterwards each
// has it back, except a folder whose backup protects it in its own way, in a
// restore that applies the backup's details to it (overwrite): the backup's
// flags win there. The per system parts (ffProtect, ffProtection)
// are in replace_unlock_bsd_test.go and pxar_fileflags_solaris_test.go.
func TestFolderProtectionRelock(t *testing.T) {
	if runtime.GOOS == "solaris" && os.Geteuid() != 0 {
		t.Skip("immutable needs root on Solaris")
	}
	// The backup: a file at the top, a folder the target already has, a new
	// folder, and a folder the backup itself protects (ffBackupProtect).
	src := ffTempDir(t)
	content := map[string]string{
		"a.txt":      "top",
		"kept/b.txt": "in a folder the target has",
		"new/c.txt":  "in a new folder",
		"own/d.txt":  "in a folder the backup protects",
	}
	for p, c := range content {
		full := filepath.Join(src, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := ffBackupProtect(filepath.Join(src, "own")); err != nil {
		t.Skipf("%s not settable here (%v: %s)", ffBackupProtectName, err, out)
	}
	pxar, meta := gap8Archive(t, src)
	if meta == nil {
		t.Fatal("no details recorded")
	}

	// The target exists and is protected, and so are its folders kept and own.
	dest := filepath.Join(ffTempDir(t), "out")
	for _, d := range []string{"kept", "own"} {
		if err := os.MkdirAll(filepath.Join(dest, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	protected := []string{filepath.Join(dest, "kept"), filepath.Join(dest, "own"), dest}
	for _, p := range protected {
		if out, err := ffProtect(p); err != nil {
			t.Skipf("%s not settable here (%v: %s)", ffProtectName, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dest, "probe"), nil, 0o644); err == nil {
		t.Fatalf("a file was made in the protected target: the test proves nothing")
	}

	kept, own, made := filepath.Join(dest, "kept"), filepath.Join(dest, "own"), filepath.Join(dest, "new")

	// Without overwrite the folders already there keep their own details, so
	// each of the three gets its own protection back; new was never protected.
	relockRestore(t, pxar, meta, dest, false, content,
		map[string]string{dest: ffProtectName, kept: ffProtectName, own: ffProtectName, made: ""},
		[]string{dest, kept, own})
	// Again over it with overwrite, as a second restore or a roll back: now
	// the backup's details are applied to the folders. own gets the backup's
	// own protection, which wins; the target and kept, which the backup does
	// not protect, get theirs back.
	relockRestore(t, pxar, meta, dest, true, content,
		map[string]string{dest: ffProtectName, kept: ffProtectName, own: ffBackupProtectName, made: ""},
		[]string{dest, kept})
}

// relockRestore restores into dest and checks the files' content, each
// folder's protection (want) and the folders the restore says it put the
// protection back on (put, in order).
func relockRestore(t *testing.T, pxar []byte, meta *BackupFileMeta, dest string, overwrite bool, content, want map[string]string, put []string) {
	t.Helper()
	notes, _ := ffRestore(t, pxar, meta, dest, overwrite)
	for _, n := range notes {
		t.Logf("note: %s", n)
	}
	for p, c := range content {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(p)))
		if err != nil || string(got) != c {
			t.Errorf("overwrite %v: %s: %q, %v; want %q", overwrite, p, got, err, c)
		}
	}
	for p, w := range want {
		got, err := ffProtection(p)
		if err != nil || got != w {
			t.Errorf("overwrite %v: %s: protection %q, %v; want %q", overwrite, p, got, err, w)
		}
	}
	var said []string
	for _, n := range notes {
		if strings.HasPrefix(n, "Folder protection") {
			said = append(said, n[strings.LastIndex(n, ": ")+2:])
		}
	}
	if strings.Join(said, "|") != strings.Join(put, "|") {
		t.Errorf("overwrite %v: protection put back on %q, want %q", overwrite, said, put)
	}
}
