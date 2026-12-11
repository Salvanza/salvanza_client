package pbscommon

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"testing"
	"unsafe"
)

// The memory of the per-file records a large restore keeps for its later
// passes (issue #180). Like TestFileMetaMemory it runs only when
// SALVANZA_META_MEM is set, and SALVANZA_META_MEM_N sets the number of records
// (1,000,000 when unset):
//
//	SALVANZA_META_MEM=1 go test -run TestExtractedFileMemory -v .

// windowsLikeExtracted makes what a full restore of a Windows volume with n
// files returns: a destination path (the restore folder and the archive path
// with backslashes) and an archive path of about 60 characters for each, with
// a folder for about every twelve files. Only the fields every written file
// has are set.
func windowsLikeExtracted(n int) []PXARExtractedFile {
	const dest = `D:\Restore\PC\C\`
	files := make([]PXARExtractedFile, 0, n)
	for i := 0; i < n; i++ {
		rel := fmt.Sprintf("Users/someone/Documents/Projects/p%04d/sub%02d/file_%08d.docx", i/5000, (i/400)%25, i)
		f := PXARExtractedFile{Size: uint64(1000 + i%50000), Mode: 0o644, RawMode: 0o100644,
			ModTime: 1700000000 + int64(i), ModNanos: uint32(i), ModTimeSet: true}
		if i%12 == 0 {
			rel = fmt.Sprintf("Users/someone/Documents/Projects/p%04d/sub%02d/folder_%08d", i/5000, (i/400)%25, i)
			f.IsDir, f.Size, f.Mode, f.RawMode = true, 0, 0o755, 0o40755
		}
		f.ArchivePath = rel
		b := []byte(dest + rel)
		for j := len(dest); j < len(b); j++ {
			if b[j] == '/' {
				b[j] = '\\'
			}
		}
		f.Path = string(b)
		files = append(files, f)
	}
	return files
}

func TestExtractedFileMemory(t *testing.T) {
	if os.Getenv(metaMemEnv) == "" {
		t.Skip("set " + metaMemEnv + "=1 to measure the memory of the restored files' records")
	}
	n := 1000000
	if v, err := strconv.Atoi(os.Getenv(metaMemEnv + "_N")); err == nil && v > 0 {
		n = v
	}
	size := unsafe.Sizeof(PXARExtractedFile{})
	t.Logf("MEM unsafe.Sizeof(PXARExtractedFile) = %d bytes", size)

	runtime.GC()
	runtime.GC()
	base := heapNow()
	files := windowsLikeExtracted(n)
	runtime.GC()
	runtime.GC()
	total := heapNow() - base
	var paths int
	for i := range files {
		paths += len(files[i].Path) + len(files[i].ArchivePath)
	}
	t.Logf("MEM %d records: heap %.1f MB, %.0f bytes per record (records %d, path text %.0f)", n,
		float64(total)/(1<<20), float64(total)/float64(n), size, float64(paths)/float64(n))
	memStep(t, "build records (growing slice)", func() any {
		var grown []PXARExtractedFile
		for i := range files {
			grown = append(grown, files[i])
		}
		return grown
	})
	runtime.KeepAlive(files)
}
