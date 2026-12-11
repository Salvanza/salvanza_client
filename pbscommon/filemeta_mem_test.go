package pbscommon

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

// The memory a restore needs for the details of a large backup (issue #180:
// about 8 million files). The test is slow and uses a lot of memory, so it runs
// only when SALVANZA_META_MEM is set; SALVANZA_META_MEM_N sets the number of
// entries (1,000,000 when unset):
//
//	SALVANZA_META_MEM=1 go test -run TestFileMetaMemory -v .

const metaMemEnv = "SALVANZA_META_MEM"

// windowsLikeMeta makes details like those of a Windows volume with n files:
// paths of about 60 characters, 40 distinct permissions, attributes, creation
// and access times, a folder for about every twelve files, and a small
// Zone.Identifier stream on one file in fifty.
func windowsLikeMeta(n int) *CombinedBackupFileMeta {
	m := &BackupFileMeta{Version: FileMetaVersion, Root: `C:\`, Captured: "2026-12-11T10:00:00Z", Host: "PC", Collected: n}
	for i := 0; i < 40; i++ {
		m.SDDLs = append(m.SDDLs, fmt.Sprintf("O:S-1-5-21-1004336348-1177238915-682003330-%dG:S-1-5-21-1004336348-1177238915-682003330-513D:AI(A;ID;FA;;;SY)(A;ID;FA;;;BA)(A;ID;0x1200a9;;;BU)", 1000+i))
	}
	zone := []byte("[ZoneTransfer]\r\nZoneId=3\r\nReferrerUrl=https://example.com/\r\nHostUrl=https://example.com/download/file.zip\r\n")
	m.Entries = make([]FileMetaEntry, 0, n)
	for i := 0; i < n; i++ {
		e := FileMetaEntry{
			Path:     fmt.Sprintf("Users/someone/Documents/Projects/p%04d/sub%02d/file_%08d.docx", i/5000, (i/400)%25, i),
			SDDLIdx:  i % 40,
			Attrs:    0x20,
			Created:  133000000000000000 + int64(i)*10000,
			Accessed: 133100000000000000 + int64(i)*10000,
		}
		if i%12 == 0 {
			e.IsDir = true
			e.Attrs = 0x10
			e.Path = fmt.Sprintf("Users/someone/Documents/Projects/p%04d/sub%02d/folder_%08d", i/5000, (i/400)%25, i)
		}
		if i%50 == 1 {
			e.Streams = []StreamEntry{{Name: ":Zone.Identifier:$DATA", Size: int64(len(zone)), Data: zone}}
		}
		m.Entries = append(m.Entries, e)
	}
	return &CombinedBackupFileMeta{Version: FileMetaVersion, Captured: m.Captured, Host: m.Host, MachineID: "machine",
		Archives: map[string]*BackupFileMeta{"C": m}}
}

// extractedFor is what a full restore of the archive returns: one written file
// or folder for every entry.
func extractedFor(m *BackupFileMeta) []PXARExtractedFile {
	files := make([]PXARExtractedFile, 0, len(m.Entries)+1)
	files = append(files, PXARExtractedFile{Path: "/restore", ArchivePath: ArchiveTopPath, IsDir: true, ModTime: 1})
	for i := range m.Entries {
		e := &m.Entries[i]
		files = append(files, PXARExtractedFile{Path: "/restore/" + e.Path, ArchivePath: e.Path, IsDir: e.IsDir, ModTime: 1})
	}
	return files
}

// heapPeak samples the live heap objects while it runs, so that the peak of a
// step is known, not only what it keeps.
type heapPeak struct {
	stop chan struct{}
	wg   sync.WaitGroup
	peak uint64
}

func heapNow() uint64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc
}

func startHeapPeak() *heapPeak {
	h := &heapPeak{stop: make(chan struct{}), peak: heapNow()}
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		t := time.NewTicker(2 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-h.stop:
				return
			case <-t.C:
				if v := heapNow(); v > h.peak {
					h.peak = v
				}
			}
		}
	}()
	return h
}

func (h *heapPeak) end() uint64 {
	close(h.stop)
	h.wg.Wait()
	if v := heapNow(); v > h.peak {
		h.peak = v
	}
	return h.peak
}

// memStep runs f and reports, in MB, how far the heap rose above where it
// started (peak), what f's result holds once the garbage is collected (kept),
// and what f allocated in all.
func memStep(t *testing.T, name string, f func() any) {
	t.Helper()
	// Twice: what a sync.Pool holds is freed only by the second collection.
	runtime.GC()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	base := before.HeapAlloc
	h := startHeapPeak()
	start := time.Now()
	res := f()
	took := time.Since(start)
	peak := h.end()
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(res)
	kept := int64(after.HeapAlloc) - int64(base)
	mb := func(v float64) float64 { return v / (1 << 20) }
	t.Logf("MEM %-34s peak %7.0f MB  kept %7.0f MB  allocated %7.0f MB  %v", name,
		mb(float64(peak-base)), mb(float64(kept)), mb(float64(after.TotalAlloc-before.TotalAlloc)), took.Round(time.Millisecond))
}

func TestFileMetaMemory(t *testing.T) {
	if os.Getenv(metaMemEnv) == "" {
		t.Skip("set " + metaMemEnv + "=1 to measure the memory of large details")
	}
	n := 1000000
	if v, err := strconv.Atoi(os.Getenv(metaMemEnv + "_N")); err == nil && v > 0 {
		n = v
	}
	blob, plain, files := metaMemInputs(t, n)
	t.Logf("MEM %d entries: blob %.1f MB gzipped, store %.1f MB of JSON, %d restored files", n, float64(len(blob))/(1<<20), float64(len(plain))/(1<<20), len(files))

	decodeBlob := func() *CombinedBackupFileMeta {
		m, err := decodeFileMetaBlob(blob, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Archives["C"].EntryCount(); got != n {
			t.Fatalf("%d entries decoded, want %d", got, n)
		}
		return m
	}
	memStep(t, "decode blob", func() any { return decodeBlob() })
	memStep(t, "decode store", func() any {
		m, err := decodeFileMetaJSON(bytes.NewReader(plain), nil)
		if err != nil {
			t.Fatal(err)
		}
		return m
	})
	meta := decodeBlob()
	memStep(t, "FileMetaItems (full restore)", func() any {
		items := FileMetaItems(meta.Archives["C"], files)
		if len(items) != n {
			t.Fatalf("%d items, want %d", len(items), n)
		}
		return items
	})
	memStep(t, "FileMetaList (what apply uses)", func() any {
		var l FileMetaList
		l.Add(meta.Archives["C"], files)
		if l.Len() != n {
			t.Fatalf("%d items, want %d", l.Len(), n)
		}
		return &l
	})
	memStep(t, "lookups for the reader", func() any {
		a := meta.Archives["C"]
		return []any{LinkInfoFor(a), FileMetaInfoFor(a), DirInitFor(a)}
	})
	runtime.KeepAlive(meta)
	meta = nil
	memStep(t, "whole: decode blob, apply's list", func() any {
		m := decodeBlob()
		var l FileMetaList
		l.Add(m.Archives["C"], files)
		return &l
	})
	runtime.KeepAlive(files)
	runtime.KeepAlive(blob)
	runtime.KeepAlive(plain)
}

// metaMemInputs makes the stored forms of windowsLikeMeta(n) and what a full
// restore of it returns; the details themselves are not kept.
func metaMemInputs(t *testing.T, n int) (blob, plain []byte, files []PXARExtractedFile) {
	src := windowsLikeMeta(n)
	blob, err := src.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteFileMetaJSON(&buf, src); err != nil {
		t.Fatal(err)
	}
	files = extractedFor(src.Archives["C"])
	// The paths of files are their own, not the details' (a restore has its
	// own copy of each).
	for i := range files {
		files[i].ArchivePath = string([]byte(files[i].ArchivePath))
	}
	return blob, buf.Bytes(), files
}
