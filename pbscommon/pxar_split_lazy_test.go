package pbscommon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"testing"
)

// countingRA counts the bytes read from a payload stream.
type countingRA struct {
	r     *bytes.Reader
	reads int
	bytes int
}

func (c *countingRA) ReadAt(p []byte, off int64) (int, error) {
	c.reads++
	c.bytes += len(p)
	return c.r.ReadAt(p, off)
}

func lazyFixture(t *testing.T) (*PXARReader, *countingRA, int) {
	t.Helper()
	meta, payload := makeSplitPXAR(t, splitOpts{}, standardEntries()...)
	cra := &countingRA{r: bytes.NewReader(payload)}
	r, err := NewSplitPXARReaderAt(bytes.NewReader(meta), int64(len(meta)), cra, int64(len(payload)))
	if err != nil {
		t.Fatal(err)
	}
	return r, cra, len(payload)
}

// Browsing a split snapshot must not read its payload stream: with the stream
// in chunks on a server, one header read per file downloaded most of it.
func TestSplitListEntriesLazyReadsNoPayload(t *testing.T) {
	r, cra, _ := lazyFixture(t)
	startReads := cra.reads // the start marker, read when the reader opens
	es, err := r.ListEntriesLazy()
	if err != nil {
		t.Fatal(err)
	}
	if cra.reads != startReads {
		t.Errorf("ListEntriesLazy read the payload stream %d times", cra.reads-startReads)
	}
	r2, cra2, _ := lazyFixture(t)
	eager, err := r2.ListEntries()
	if err != nil {
		t.Fatal(err)
	}
	if cra2.reads == startReads {
		t.Error("ListEntries was expected to check payload headers (the lazy test would prove nothing)")
	}
	if len(es) != len(eager) {
		t.Fatalf("lazy listing has %d entries, eager %d", len(es), len(eager))
	}
	for i := range es {
		if es[i].Path != eager[i].Path || es[i].Size != eager[i].Size || es[i].IsDir != eager[i].IsDir {
			t.Errorf("entry %d differs: lazy %+v, eager %+v", i, es[i], eager[i])
		}
	}
}

// Looking for a sidecar that is not there (an official client's archive has
// none) must not read the payload stream either.
func TestSplitReadVirtualFileMissingReadsNoPayload(t *testing.T) {
	r, cra, _ := lazyFixture(t)
	startReads := cra.reads
	if _, err := r.ReadVirtualFile(".proxmox_backup_client_meta.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v, want ErrNotExist", err)
	}
	if cra.reads != startReads {
		t.Errorf("ReadVirtualFile read the payload stream %d times for a missing file", cra.reads-startReads)
	}
}

// A found sidecar still reads its own content, and only that.
func TestSplitReadVirtualFileFoundReadsOnlyThatFile(t *testing.T) {
	r, cra, total := lazyFixture(t)
	got, err := r.ReadVirtualFile("hello.txt")
	if err != nil || string(got) != "hello world\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	if cra.bytes > 16+16+len(got)+64 || cra.bytes >= total {
		t.Errorf("read %d payload bytes of %d for one small file", cra.bytes, total)
	}
}

// A reference outside the payload stream is still refused when listing lazily;
// a reference at a wrong header is refused when the file is read.
func TestSplitListEntriesLazyStillChecksBounds(t *testing.T) {
	entries := []pxarEntry{pxarFile("a.txt", []byte("aaaa"))}
	meta, payload := makeSplitPXAR(t, splitOpts{}, entries...)
	refPos := bytes.Index(meta, func() []byte {
		b := make([]byte, 8)
		binary.LittleEndian.PutUint64(b, PXAR_PAYLOAD_REF)
		return b
	}())
	if refPos < 0 {
		t.Fatal("no PAYLOAD_REF in fixture")
	}
	bad := append([]byte(nil), meta...)
	binary.LittleEndian.PutUint64(bad[refPos+16:refPos+24], uint64(len(payload))+100)
	if _, err := splitReader(t, bad, payload).ListEntriesLazy(); err == nil {
		t.Error("a reference past the end of the payload stream was accepted")
	}
	wrong := append([]byte(nil), meta...)
	binary.LittleEndian.PutUint64(wrong[refPos+24:refPos+32], 5)
	r := splitReader(t, wrong, payload)
	if _, err := r.ListEntriesLazy(); err != nil {
		t.Fatalf("a wrong-size reference should only fail on read, got %v", err)
	}
	if _, err := r.ReadVirtualFile("a.txt"); err == nil {
		t.Error("a wrong-size reference returned content")
	}
}
