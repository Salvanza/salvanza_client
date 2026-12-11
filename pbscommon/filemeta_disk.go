package pbscommon

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/maphash"
	"io"
	"sort"
	"sync"
)

// The details of a large restore kept on disk.
//
// Decoded, the details take about 300 bytes a file (issue #180: 302 MB for a
// million files of a Windows volume), and a restore kept them from before the
// first file was written until the last detail was put back. Past
// FileMetaSpillAt entries the decoder writes an archive's entries to a
// temporary file (spill_file.go) instead, each as the JSON it came as, and keeps
// only an index: for each entry the hash of its path and where it is in the
// file, 16 bytes. Everything a restore looks details up by goes by path
// (FileMetaList, the lookups the reader gets, the folders' times), through
// EachEntry or the index; nothing needs them all in memory at once.
//
// The details are not in the order the archive is: each system's collector
// records them as its walk meets them, and an older backup's order is
// whatever it was. So they are found by path, through the index, rather than
// read side by side with the archive.

// FileMetaSpillAt is how many entries of one archive the decoder keeps in
// memory before it moves them to disk. Tests set it lower.
var FileMetaSpillAt = 100000

// entryRef is where one entry is: the hash of its path, and its position (in
// the file for an entryStore, in Entries for an in-memory index).
type entryRef struct {
	h   uint64
	off int64
}

// entryIndex finds entries by path: refs sorted by hash, then by position, so
// that of two entries with the same path the later one is found (as a map
// filled in order keeps the last).
type entryIndex struct {
	seed maphash.Seed
	refs []entryRef
}

func newEntryIndex(n int) *entryIndex {
	return &entryIndex{seed: maphash.MakeSeed(), refs: make([]entryRef, 0, n)}
}

func (x *entryIndex) hash(path string) uint64 { return maphash.String(x.seed, path) }

func (x *entryIndex) add(path string, off int64) {
	x.refs = append(x.refs, entryRef{h: x.hash(path), off: off})
}

func (x *entryIndex) sort() {
	sort.Slice(x.refs, func(i, j int) bool {
		a, b := x.refs[i], x.refs[j]
		return a.h < b.h || a.h == b.h && a.off < b.off
	})
}

// candidates calls fn with the positions of the entries whose path has the
// hash of path, the last first, until fn returns true.
func (x *entryIndex) candidates(path string, fn func(off int64) bool) {
	h := x.hash(path)
	i := sort.Search(len(x.refs), func(i int) bool { return x.refs[i].h > h })
	for i--; i >= 0 && x.refs[i].h == h; i-- {
		if fn(x.refs[i].off) {
			return
		}
	}
}

// entryStore is an archive's entries in a temporary file: each its length and
// JSON, one after the other in the order decoded.
type entryStore struct {
	file *spillFile
	n    int
	idx  *entryIndex
	err  error

	mu  sync.Mutex // buf, for readAt
	buf []byte
}

func newEntryStore(hint int) (*entryStore, error) {
	f, err := newSpillFile()
	if err != nil {
		return nil, err
	}
	return &entryStore{file: f, idx: newEntryIndex(hint)}, nil
}

func (s *entryStore) add(e *FileMetaEntry) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	rec := binary.AppendUvarint(make([]byte, 0, len(b)+binary.MaxVarintLen64), uint64(len(b)))
	off, err := s.file.write(append(rec, b...))
	if err != nil {
		return err
	}
	s.idx.add(e.Path, off)
	s.n++
	return nil
}

// done makes the store readable once every entry is in.
func (s *entryStore) done() error {
	s.idx.sort()
	return s.file.flush()
}

// readAt decodes the entry that starts at off.
func (s *entryStore) readAt(off int64, e *FileMetaEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cap(s.buf) < 1024 {
		s.buf = make([]byte, 1024)
	}
	head := s.buf[:min(int64(cap(s.buf)), s.file.size-off)]
	if _, err := s.file.f.ReadAt(head, off); err != nil && err != io.EOF {
		return err
	}
	n, k := binary.Uvarint(head)
	if k <= 0 || off+int64(k)+int64(n) > s.file.size {
		return errBadRecord
	}
	if int64(len(head)) < int64(k)+int64(n) {
		s.buf = make([]byte, int64(k)+int64(n))
		head = s.buf
		if _, err := s.file.f.ReadAt(head, off); err != nil && err != io.EOF {
			return err
		}
	}
	*e = FileMetaEntry{}
	return json.Unmarshal(head[k:int64(k)+int64(n)], e)
}

// each decodes the entries in order.
func (s *entryStore) each(fn func(e *FileMetaEntry) bool) error {
	r := bufio.NewReaderSize(s.file.section(), 256<<10)
	var body []byte
	for i := 0; i < s.n; i++ {
		n, err := binary.ReadUvarint(r)
		if err != nil {
			return fmt.Errorf("file details kept on disk, entry %d: %w", i+1, err)
		}
		if uint64(cap(body)) < n {
			body = make([]byte, n)
		}
		body = body[:n]
		if _, err := io.ReadFull(r, body); err != nil {
			return fmt.Errorf("file details kept on disk, entry %d: %w", i+1, err)
		}
		var e FileMetaEntry
		if err := json.Unmarshal(body, &e); err != nil {
			return fmt.Errorf("file details kept on disk, entry %d: %w", i+1, err)
		}
		if !fn(&e) {
			break
		}
	}
	return nil
}

func (s *entryStore) close() error {
	if s == nil {
		return nil
	}
	return s.file.close()
}

// EntriesOnDisk reports whether m's entries are kept in a temporary file
// rather than in Entries.
func (m *BackupFileMeta) EntriesOnDisk() bool { return m != nil && m.store != nil }

// EntryCount is the number of m's entries, in memory or on disk.
func (m *BackupFileMeta) EntryCount() int {
	switch {
	case m == nil:
		return 0
	case m.store != nil:
		return m.store.n
	}
	return len(m.Entries)
}

// EachEntry calls fn with each of m's entries in order, until fn returns
// false. An entry kept on disk is decoded for the call: fn may keep it (it is
// its own copy) but changing it changes nothing in m.
func (m *BackupFileMeta) EachEntry(fn func(e *FileMetaEntry) bool) error {
	if m == nil {
		return nil
	}
	if m.store != nil {
		return m.store.each(fn)
	}
	for i := range m.Entries {
		if !fn(&m.Entries[i]) {
			break
		}
	}
	return nil
}

// Close frees the temporary file of m's entries, if they have one; they are
// all gone then. The file goes when the process ends in any case.
func (m *BackupFileMeta) Close() error {
	if m == nil || m.store == nil {
		return nil
	}
	err := m.store.close()
	m.store = nil
	return err
}

// Close frees the temporary files of the archives' entries (see
// BackupFileMeta.Close).
func (m *CombinedBackupFileMeta) Close() error {
	if m == nil {
		return nil
	}
	var first error
	for _, a := range m.Archives {
		if err := a.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// entryFinder looks up an archive's entries by path. For entries in memory it
// is an index made for the purpose (16 bytes an entry, where a map of the
// paths took about 100); entries on disk have theirs.
type entryFinder struct {
	meta *BackupFileMeta
	idx  *entryIndex
}

func newEntryFinder(meta *BackupFileMeta) *entryFinder {
	if meta.store != nil {
		return &entryFinder{meta: meta, idx: meta.store.idx}
	}
	idx := newEntryIndex(len(meta.Entries))
	for i := range meta.Entries {
		idx.add(meta.Entries[i].Path, int64(i))
	}
	idx.sort()
	return &entryFinder{meta: meta, idx: idx}
}

// maybe reports whether an entry may be recorded for path: certainly for
// entries in memory, by the hash of the path for entries on disk (which are
// not read for it).
func (f *entryFinder) maybe(path string) bool {
	found := false
	f.idx.candidates(path, func(off int64) bool {
		found = f.meta.store != nil || f.meta.Entries[off].Path == path
		return found
	})
	return found
}

// find returns the entry recorded for path (the last one, when there are
// several), and whether there is one. An entry in memory is a copy of m's.
func (f *entryFinder) find(path string) (e FileMetaEntry, ok bool, err error) {
	f.idx.candidates(path, func(off int64) bool {
		if f.meta.store != nil {
			var got FileMetaEntry
			if err = f.meta.store.readAt(off, &got); err != nil {
				return true
			}
			if got.Path == path {
				e, ok = got, true
				return true
			}
			return false
		}
		if f.meta.Entries[off].Path == path {
			e, ok = f.meta.Entries[off], true
			return true
		}
		return false
	})
	return e, ok, err
}
