package pbscommon

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Decoding the details one entry at a time.
//
// The details of a large volume are big: about 130 MB of JSON for a million
// files, 1 GB or more for the 8 million of issue #180. Reading all of that text
// into memory and then decoding it, as json.Unmarshal and json.Decoder.Decode
// both do, needed the text, the decoded entries and the growing copies of the
// entry list at the same time: about three times what the entries keep. Here
// the text is read as it comes, each archive's entries are decoded one by one
// into a list made once at its final size (the count the archive records), and
// only the small fields around them are collected and decoded as a whole. The
// format is the same JSON as before, and the result is what json.Unmarshal
// makes of it.

// maxEntriesHint bounds the room made in advance for an archive's entries from
// the count it records, so that a damaged count cannot ask for more memory than
// any real backup needs; a larger list still grows as it is read.
const maxEntriesHint = 1 << 25

// decodeFileMetaStream decodes the details from r, keeping the entries sel
// selects (all of them when sel is nil). With whole, as json.Unmarshal,
// nothing but white space may follow them.
func decodeFileMetaStream(r io.Reader, whole bool, sel FileMetaSelection) (*CombinedBackupFileMeta, error) {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	meta := &CombinedBackupFileMeta{}
	switch tok {
	case nil:
		// JSON null decodes to the zero value, as json.Unmarshal has it.
	case json.Delim('{'):
		if err := decodeCombinedFields(dec, meta, sel); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("file details: an object was expected, not %v", tok)
	}
	if whole {
		if _, err := dec.Token(); err != io.EOF {
			return nil, errors.New("file details: unexpected data after the end")
		}
	}
	return meta, nil
}

// decodeCombinedFields reads the fields of the snapshot's details, after the
// opening brace, up to and including the closing one.
func decodeCombinedFields(dec *json.Decoder, meta *CombinedBackupFileMeta, sel FileMetaSelection) error {
	head := []byte{'{'}
	var archives map[string]*BackupFileMeta
	for dec.More() {
		key, err := objectKey(dec)
		if err != nil {
			return err
		}
		if strings.EqualFold(key, "archives") {
			if archives, err = decodeArchives(dec, archives, sel); err != nil {
				return err
			}
			continue
		}
		if head, err = appendRawField(dec, head, key); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	if err := json.Unmarshal(closeObject(head), meta); err != nil {
		return err
	}
	meta.Archives = archives
	return nil
}

// decodeArchives reads the archives' object (or null) into m, which it makes
// when needed and returns, as json.Unmarshal fills a map.
func decodeArchives(dec *json.Decoder, m map[string]*BackupFileMeta, sel FileMetaSelection) (map[string]*BackupFileMeta, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if tok == nil {
		return nil, nil
	}
	if tok != json.Delim('{') {
		return nil, fmt.Errorf("file details: archives: an object was expected, not %v", tok)
	}
	if m == nil {
		m = map[string]*BackupFileMeta{}
	}
	for dec.More() {
		name, err := objectKey(dec)
		if err != nil {
			return nil, err
		}
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch tok {
		case nil:
			m[name] = nil
		case json.Delim('{'):
			a, err := decodeArchive(dec, sel.keepFor(name))
			if err != nil {
				return nil, fmt.Errorf("file details of %s: %w", name, err)
			}
			m[name] = a
		default:
			return nil, fmt.Errorf("file details of %s: an object was expected, not %v", name, tok)
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return m, nil
}

// decodeArchive reads one archive's details, after the opening brace, up to
// and including the closing one, keeping the entries keep is true for (all of
// them when keep is nil).
func decodeArchive(dec *json.Decoder, keep func(path string) bool) (*BackupFileMeta, error) {
	head := []byte{'{'}
	hint := 0
	var entries []FileMetaEntry
	var store *entryStore
	haveEntries := false
	fail := func(err error) (*BackupFileMeta, error) {
		_ = store.close()
		return nil, err
	}
	for dec.More() {
		key, err := objectKey(dec)
		if err != nil {
			return fail(err)
		}
		if strings.EqualFold(key, "entries") {
			_ = store.close() // a second list of entries replaces the first, as json.Unmarshal has it
			if entries, store, err = decodeEntries(dec, hint, keep); err != nil {
				return fail(err)
			}
			haveEntries = true
			continue
		}
		start := len(head)
		if head, err = appendRawField(dec, head, key); err != nil {
			return fail(err)
		}
		// The count of entries, written before them: room for all of them is
		// made at once. When only some are kept, the list grows as they come.
		if strings.EqualFold(key, "collected") && keep == nil {
			var n int
			if json.Unmarshal(head[start+len(fieldName(key)):len(head)-1], &n) == nil && n > 0 {
				hint = min(n, maxEntriesHint)
			}
		}
	}
	if _, err := dec.Token(); err != nil {
		return fail(err)
	}
	a := &BackupFileMeta{}
	if err := json.Unmarshal(closeObject(head), a); err != nil {
		return fail(err)
	}
	if haveEntries {
		a.Entries, a.store = entries, store
	}
	return a, nil
}

// decodeEntries reads an archive's list of entries (or null), each on its own,
// and keeps those keep is true for (every one when keep is nil). Past
// FileMetaSpillAt of them it keeps them on disk (filemeta_disk.go) and returns
// them as the store, with no entries; when no temporary file can be made they
// stay in memory.
func decodeEntries(dec *json.Decoder, hint int, keep func(path string) bool) ([]FileMetaEntry, *entryStore, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	if tok == nil {
		return nil, nil, nil
	}
	if tok != json.Delim('[') {
		return nil, nil, fmt.Errorf("entries: a list was expected, not %v", tok)
	}
	var store *entryStore
	ok := false
	defer func() {
		if !ok {
			_ = store.close()
		}
	}()
	// Room for no more entries than are kept in memory.
	entries := make([]FileMetaEntry, 0, min(hint, FileMetaSpillAt+1))
	inMemory := false // no temporary file could be made
	read := 0
	for dec.More() {
		read++
		var e FileMetaEntry
		if err := dec.Decode(&e); err != nil {
			return nil, nil, fmt.Errorf("entry %d: %w", read, err)
		}
		if keep != nil && !keep(e.Path) {
			continue
		}
		if store != nil {
			if err := store.add(&e); err != nil {
				return nil, nil, fmt.Errorf("file details kept on disk: %w", err)
			}
			continue
		}
		entries = append(entries, e)
		if len(entries) > FileMetaSpillAt && !inMemory {
			s, serr := newEntryStore(max(hint, len(entries)))
			if serr != nil {
				inMemory = true
				continue
			}
			store = s
			for i := range entries {
				if err := store.add(&entries[i]); err != nil {
					return nil, nil, fmt.Errorf("file details kept on disk: %w", err)
				}
			}
			entries = nil
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, nil, err
	}
	if store != nil {
		if err := store.done(); err != nil {
			return nil, nil, fmt.Errorf("file details kept on disk: %w", err)
		}
	}
	ok = true
	return entries, store, nil
}

// objectKey reads the next key of an object.
func objectKey(dec *json.Decoder) (string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	key, ok := tok.(string)
	if !ok {
		return "", fmt.Errorf("file details: a field name was expected, not %v", tok)
	}
	return key, nil
}

// fieldName is key as it starts a field: quoted, and a colon.
func fieldName(key string) []byte {
	b, _ := json.Marshal(key)
	return append(b, ':')
}

// appendRawField reads the value of the field key and adds the field to the
// object text head, followed by a comma.
func appendRawField(dec *json.Decoder, head []byte, key string) ([]byte, error) {
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return head, err
	}
	head = append(head, fieldName(key)...)
	head = append(head, raw...)
	return append(head, ','), nil
}

// closeObject ends the object text head, whose last field has a comma after it
// (or that has no field).
func closeObject(head []byte) []byte {
	if head[len(head)-1] == ',' {
		head = head[:len(head)-1]
	}
	return append(head, '}')
}
