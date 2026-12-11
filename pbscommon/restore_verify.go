package pbscommon

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
)

// VerifyRestoredFiles re-reads every file the restore wrote and compares its
// size and SHA-256 with the hash taken from the archive stream while the file
// was being written (PXARReader.SetHashFiles). A mismatch means what is on
// disk is not what PBS delivered (disk/filesystem fault, something else
// touched the file). Nothing is ever deleted or repaired here, only reported.
// The app's and the text window's restores both use it.
//
// onProgress is called (from several goroutines) with the number of files
// checked so far, the total, and the path just started.
func VerifyRestoredFiles(ctx context.Context, files []PXARExtractedFile, onProgress func(done, total int, path string)) (verified int, failures []string, err error) {
	r, err := VerifyRestored(ctx, files, onProgress)
	return r.Verified, r.Failures, err
}

// VerifyReport is what VerifyRestored found.
type VerifyReport struct {
	// Verified files match the snapshot; Failures say why one does not.
	Verified int
	Failures []string
	// EFSNotCompared counts the encrypted (EFS) files whose content could not
	// be compared: this account may not read their raw form.
	EFSNotCompared int
}

// Note is the one line on encrypted files whose content was not compared, or "".
func (r VerifyReport) Note() string {
	if r.EFSNotCompared == 0 {
		return ""
	}
	return fmt.Sprintf("%d encrypted (EFS) files: content not compared (only the account that restored them, or a backup operator, can read their raw form)", r.EFSNotCompared)
}

// VerifyRestored is VerifyRestoredFiles with the encrypted files counted
// apart. A file restored encrypted (EFS) is compared as its raw export, which
// is what the snapshot holds (its size and hash are those of the export, not of
// the plain text a read through the file API gives, which is a different size
// and, for another account, not readable). When the raw form cannot be read the
// file is left uncompared and counted in EFSNotCompared, once, not failed.
func VerifyRestored(ctx context.Context, files []PXARExtractedFile, onProgress func(done, total int, path string)) (VerifyReport, error) {
	return VerifyRestoredOf(ctx, FileSlice(files), onProgress)
}

// VerifyRestoredOf is VerifyRestored for any list. The list is read twice, to
// count the files to check and to hand them to the workers, so that it need
// not be in memory.
func VerifyRestoredOf(ctx context.Context, files RestoredFiles, onProgress func(done, total int, path string)) (VerifyReport, error) {
	wanted := func(f *PXARExtractedFile) bool { return !f.Skipped && !f.IsDir && f.SHA256() != nil }
	total := 0
	if err := files.Each(func(_ int, f *PXARExtractedFile) bool {
		if wanted(f) {
			total++
		}
		return true
	}); err != nil {
		return VerifyReport{}, err
	}

	const workers = 4
	var (
		done       atomic.Int64
		okCount    atomic.Int64
		efsSkipped atomic.Int64
		mu         sync.Mutex
		wg         sync.WaitGroup
		failList   []string
	)
	cancelled := func() bool { return ctx != nil && ctx.Err() != nil }
	todo := make(chan PXARExtractedFile, workers*4)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range todo {
				if cancelled() {
					continue // drain: the reader stops at the next record
				}
				if onProgress != nil {
					onProgress(int(done.Load()), total, f.Path)
				}
				reason, skipped := verifyOneFile(f)
				switch {
				case skipped:
					efsSkipped.Add(1)
				case reason != "":
					mu.Lock()
					failList = append(failList, fmt.Sprintf("%s: %s", f.Path, reason))
					mu.Unlock()
				default:
					okCount.Add(1)
				}
				done.Add(1)
			}
		}()
	}
	err := files.Each(func(_ int, f *PXARExtractedFile) bool {
		if cancelled() {
			return false
		}
		if wanted(f) {
			todo <- *f
		}
		return true
	})
	close(todo)
	wg.Wait()
	rep := VerifyReport{Verified: int(okCount.Load()), Failures: failList, EFSNotCompared: int(efsSkipped.Load())}
	if cancelled() {
		return rep, fmt.Errorf("restore cancelled while verifying")
	}
	return rep, err
}

// verifyOneFile returns "" when the file on disk matches, otherwise why not;
// notCompared is true for an encrypted file whose raw form cannot be read here.
func verifyOneFile(f PXARExtractedFile) (reason string, notCompared bool) {
	if f.EFS() == EFSRestored {
		size, sum, err := efsRawSum(f.Path)
		if err != nil {
			return "", true
		}
		if uint64(size) != f.Size {
			return fmt.Sprintf("the encrypted file's raw form is %d bytes, snapshot has %d", size, f.Size), false
		}
		if !bytes.Equal(sum, f.SHA256()) {
			return "content on disk differs from what was received from the snapshot", false
		}
		return "", false
	}
	return verifyPlainFile(f), false
}

func verifyPlainFile(f PXARExtractedFile) string {
	fh, err := os.Open(OSPath(f.Path)) // the \\?\ form for a name ending in a dot or space
	if err != nil {
		return fmt.Sprintf("cannot be read back (%v)", err)
	}
	defer func() { _ = fh.Close() }()
	st, err := fh.Stat()
	if err != nil {
		return fmt.Sprintf("cannot be read back (%v)", err)
	}
	if uint64(st.Size()) != f.Size {
		return fmt.Sprintf("size on disk is %d bytes, snapshot has %d", st.Size(), f.Size)
	}
	h := sha256.New()
	if _, err := io.Copy(h, fh); err != nil {
		return fmt.Sprintf("cannot be read back (%v)", err)
	}
	if !bytes.Equal(h.Sum(nil), f.SHA256()) {
		return "content on disk differs from what was received from the snapshot"
	}
	return ""
}
