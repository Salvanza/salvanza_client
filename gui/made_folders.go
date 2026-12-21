package main

import (
	"path/filepath"
	"strings"
	"sync"
)

// errNotMadeHere: the folder browser renames only a folder it made itself
// (its New folder), never any other: the service runs as SYSTEM or root and
// could otherwise rename any folder on the computer (C:\Windows, /etc).
// A sentence for the page, as webNeedsAdmin's (actor.go).
var errNotMadeHere error = notMadeHere{}

type notMadeHere struct{}

func (notMadeHere) Error() string {
	return "Only a folder made in this folder browser can be renamed here."
}

// madeFolderCap is the most folders the record keeps; past it the oldest is
// let go (it can then no longer be renamed here, as any other folder).
const madeFolderCap = 1000

// madeFolders records the folders the folder browser made (createFolderFor),
// by their full path as the system compares it (without case on Windows and
// macOS), for the life of the process: in memory only, so a restart of the
// service or the app forgets them, and at most madeFolderCap of them. The
// zero value is ready to use.
type madeFolders struct {
	mu    sync.Mutex
	paths map[string]string // key -> the path as made or last renamed
	order []string          // keys, oldest first
}

// madeFolderKey is p as the system compares paths.
func madeFolderKey(p string) string {
	p = filepath.Clean(p)
	if foldsCase {
		p = strings.ToLower(p)
	}
	return p
}

// add records p, as the newest.
func (m *madeFolders) add(p string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.paths == nil {
		m.paths = map[string]string{}
	}
	k := madeFolderKey(p)
	if _, ok := m.paths[k]; ok {
		m.dropKey(k)
	}
	m.paths[k] = filepath.Clean(p)
	m.order = append(m.order, k)
	for len(m.order) > madeFolderCap {
		delete(m.paths, m.order[0])
		m.order = m.order[1:]
	}
}

// has reports whether p is a folder the browser made.
func (m *madeFolders) has(p string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.paths[madeFolderKey(p)]
	return ok
}

// renamed records that the folder from is now to: from itself, and any
// folder made inside it, which moved with it.
func (m *madeFolders) renamed(from, to string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fromKey := madeFolderKey(from)
	if _, ok := m.paths[fromKey]; !ok {
		return
	}
	from, to = filepath.Clean(from), filepath.Clean(to)
	// A stale entry at the new name (a folder made there once and gone
	// since) gives way, so no key is in order twice.
	if toKey := madeFolderKey(to); toKey != fromKey {
		if _, ok := m.paths[toKey]; ok {
			delete(m.paths, toKey)
			m.dropKey(toKey)
		}
	}
	for i, k := range m.order {
		old := m.paths[k]
		if !withinFolder(old, from) || len(old) < len(from) {
			continue
		}
		moved := to + old[len(from):]
		nk := madeFolderKey(moved)
		delete(m.paths, k)
		m.paths[nk] = moved
		m.order[i] = nk
	}
}

// dropKey removes k from order (the caller holds mu).
func (m *madeFolders) dropKey(k string) {
	for i, o := range m.order {
		if o == k {
			m.order = append(m.order[:i], m.order[i+1:]...)
			return
		}
	}
}
