import { useState, useCallback, useEffect, useLayoutEffect, useRef } from 'react'
import { Tree, TreeItem, TreeItemLayout, Spinner } from '@fluentui/react-components'
import { Folder20Regular, Document20Regular } from '@fluentui/react-icons'
import {
  normPath, isUnder, shownState, computeReincludeExcludes,
  realRoots, withPickRoots, addFilePick, removeFilePick, foldPicksInto, pickCovers,
} from './treeSelection'
import { useTranslation } from '../i18n/i18nContext'
import { sortEntries, browsedOS } from './pickerLogic'

// How often the open folders are read again (see refreshQuietly).
const REFRESH_MS = 3000

// The same rows, in the same order: nothing to redraw.
export function sameEntries(a, b) {
  if (a.length !== b.length) return false
  for (let i = 0; i < a.length; i++) {
    if (a[i].path !== b[i].path || !!a[i].is_dir !== !!b[i].is_dir) return false
  }
  return true
}

// treeOrder is a folder's rows in the order the system's file browser
// shows them: folders first, then natural order with case ignored (dir9
// before dir10). The roots (drives, /) keep the service's order. Hidden
// items stay: what the tree shows is what is backed up (they are drawn
// paler, as File Explorer draws them when shown).
function treeOrder(path, entries) {
  return path === '' ? entries : sortEntries(entries, browsedOS(path))
}

let ListDirectoryFn = null
if (window.go) {
  ListDirectoryFn = window.go.main.App.ListDirectory
}

// DirectoryTree — an Explorer-style, lazily-loaded folder/file picker
// replacing the old plain-textarea directory list. Notes:
//   - A lone FILE (no ticked folder above it) can be ticked. An archive is
//     always rooted at a folder, so the top of the file's path (drive, share
//     or /) becomes a backup folder and exclusion rules keep only the folders
//     on the path and the file (see "Lone files" in treeSelection.js). Those
//     files are `picks`; the tops they add to `roots` are not shown as ticked
//     folders (realRoots). Every folder above a lone file reads 'mixed'.
//   - Clicking a 'mixed' box ticks that folder as a whole (Fluent reports
//     mixed to checked), the same as for a ticked folder with a carve-out:
//     lone files under it are folded into it. So clicking a part-ticked
//     folder never unticks the lone files below it; untick the file itself.
//   - Arbitrary re-inclusion depth: unchecking a folder excludes everything
//     under it; re-checking one specific item back removes JUST as much of
//     that exclusion as needed (the ancestor exclude is replaced by excluding
//     that ancestor's OTHER children instead), which needs every level
//     between the exclude and the item to already be loaded — true by
//     construction, since the tree has to be expanded that far for the
//     checkbox to be clickable at all.
//   - The ticks show what the backup holds: `patterns` (the lines of the
//     exclusion box, lone-file rules included) are read with the tree's own
//     unticked folders as the backup reads them (shownState), so a pattern
//     that wins over a tick, or a rule line taken out by hand, shows. A
//     ticked folder with a row shown below it that is not ticked reads
//     part-ticked. `patterns` null (the official client's pattern style):
//     the ticks alone.
//   - `view` (optional) is an object the parent keeps while its form is open:
//     the opened folders, their listings and the scroll position are written
//     to it and read back when the tree is drawn again, so a tab switch that
//     unmounts the tree does not close the folders. The open folders are read
//     again at once on the way back.
export default function DirectoryTree({ roots: allRoots, excludes, picks = [], patterns = null, onChange: emit, view = null }) {
  const { t } = useTranslation()
  // The folders ticked as a whole; the tops kept only for lone files are
  // added back on every change.
  const roots = realRoots(allRoots, picks)
  const onChange = ({ roots: real, excludes: ex, picks: pk = picks }) =>
    emit({ roots: withPickRoots(real, pk), excludes: ex, picks: pk })
  // path -> DirEntry[] | 'loading' | 'error'. A listing kept in `view` that
  // was still loading is read again (the read was lost with the unmount).
  const [childrenByPath, setChildrenByPath] = useState(() => {
    const kept = (view && view.children) || {}
    return Object.fromEntries(Object.entries(kept).filter(([, v]) => Array.isArray(v)))
  })
  const [openItems, setOpenItems] = useState(() => (view && view.open) || new Set())
  useEffect(() => {
    if (view) {
      view.children = childrenByPath
      view.open = openItems
    }
  }, [view, childrenByPath, openItems])

  const loadChildren = useCallback(async (path) => {
    if (!ListDirectoryFn) return
    const key = normPath(path)
    // Read again on every open, so folders made or removed since show up;
    // a list already shown stays until the new one comes.
    setChildrenByPath((prev) => (Array.isArray(prev[key]) ? prev : { ...prev, [key]: 'loading' }))
    try {
      const entries = await ListDirectoryFn(path)
      // A row without a path is a note (a long folder shown in part to the
      // web page), not something to tick.
      setChildrenByPath((prev) => ({ ...prev, [key]: treeOrder(path, (entries || []).filter((e) => e.path)) }))
    } catch (err) {
      console.error('ListDirectory failed for', path, err)
      setChildrenByPath((prev) => ({ ...prev, [key]: 'error' }))
    }
  }, [])

  // Like the system's own dialogs, the open folders follow the disk: every
  // REFRESH_MS while the page is shown, each open folder is read again and
  // its rows change only if what is in it did (sameEntries). A folder still
  // being read is not asked again; a read that fails keeps the rows shown.
  const openPathsRef = useRef(null)
  if (openPathsRef.current === null) openPathsRef.current = new Set((view && view.openPaths) || [])
  const readingRef = useRef(new Set())

  // Bootstrap the roots (drive letters / "/") on first mount, and read the
  // folders kept open (view) again.
  useEffect(() => {
    loadChildren('')
    openPathsRef.current.forEach((p) => loadChildren(p))
  }, [loadChildren])
  const refreshQuietly = useCallback(async (path) => {
    if (!ListDirectoryFn) return
    const key = normPath(path)
    if (readingRef.current.has(key)) return
    readingRef.current.add(key)
    try {
      const entries = treeOrder(path, ((await ListDirectoryFn(path)) || []).filter((e) => e.path))
      setChildrenByPath((prev) => (!Array.isArray(prev[key]) || sameEntries(prev[key], entries) ? prev : { ...prev, [key]: entries }))
    } catch (_err) {
      // keep what is shown; the next look tries again
    } finally {
      readingRef.current.delete(key)
    }
  }, [])
  useEffect(() => {
    const id = setInterval(() => {
      if (document.hidden) return
      refreshQuietly('')
      openPathsRef.current.forEach((p) => refreshQuietly(p))
    }, REFRESH_MS)
    return () => clearInterval(id)
  }, [refreshQuietly])

  const handleOpenChange = (_e, data) => {
    setOpenItems(data.openItems)
    const path = data.value
    const key = normPath(path)
    if (data.open) openPathsRef.current.add(path)
    else openPathsRef.current.delete(path)
    if (view) view.openPaths = [...openPathsRef.current]
    if (data.open && childrenByPath[key] !== 'loading') {
      loadChildren(path)
    }
  }

  // Re-include `path`, which is currently excluded only because an ANCESTOR
  // of it is in `excludes` (a whole-folder exclude covering it). Replace that
  // one ancestor-level exclude with excludes on every SIBLING along the path
  // down to `path`, so only `path` (and its subtree) comes back — everything
  // else the ancestor exclude used to cover stays excluded. Every directory
  // level walked here is guaranteed already loaded: the tree had to be
  // expanded that far for this checkbox to be clickable in the first place.
  const reinclude = (path, ancestorExclude) => {
    onChange({ roots, excludes: computeReincludeExcludes(childrenByPath, excludes, path, ancestorExclude) })
  }

  // Looks up a rendered node's own DirEntry (for its is_dir flag) from
  // whichever parent listing produced it — every node the user can click is
  // necessarily in some loaded listing already.
  const findNode = (path) => {
    for (const kids of Object.values(childrenByPath)) {
      if (!Array.isArray(kids)) continue
      const hit = kids.find((k) => k.path === path)
      if (hit) return hit
    }
    return null
  }

  const handleCheckedChange = (_e, data) => {
    const path = data.value
    const wantChecked = data.checked === true
    const p = normPath(path)
    const coveringRoot = roots.find((r) => isUnder(r, p))

    if (wantChecked) {
      if (!coveringRoot) {
        const node = findNode(path)
        if (!node) return
        if (!node.is_dir) {
          // A lone file: ticked on its own (see doc comment).
          onChange({ roots, excludes, picks: addFilePick(allRoots, picks, path).picks })
          return
        }
        // Fold any already-checked roots living UNDER this one into it —
        // otherwise checking a parent whose child was independently checked
        // (the 'mixed' case) would leave both as separate roots, backing the
        // child up twice (once standalone, once again as part of the parent).
        // Lone files under it are folded in the same way.
        onChange({
          roots: [...roots.filter((r) => !isUnder(path, r)), path],
          excludes: excludes.filter((e) => !isUnder(path, e)),
          picks: foldPicksInto(picks, path),
        })
        return
      }
      const directAncestorExclude = excludes.find((e) => isUnder(e, p))
      if (directAncestorExclude) {
        reinclude(path, directAncestorExclude)
        return
      }
      // Already covered by a root and not itself excluded. If this node is
      // 'mixed' only because something BELOW it is excluded, clicking its
      // checkbox (Fluent reports mixed->checked as wantChecked=true, same as
      // a fresh check) re-selects everything under it, same convention as
      // BFW's own parent checkbox.
      const nestedExcludes = excludes.filter((e) => isUnder(p, e))
      if (nestedExcludes.length > 0) {
        onChange({ roots, excludes: excludes.filter((e) => !isUnder(p, e)) })
      }
      return
    }

    // Unchecking.
    if (!coveringRoot && picks.some((pk) => pickCovers(pk, path))) {
      // A lone file: its rules go, and its top when nothing else needs it.
      onChange({ roots, excludes, picks: removeFilePick(allRoots, picks, path).picks })
      return
    }
    if (coveringRoot && normPath(coveringRoot) === p) {
      // This IS one of the top-level included roots — drop it entirely.
      onChange({
        roots: roots.filter((r) => normPath(r) !== p),
        excludes: excludes.filter((e) => !isUnder(path, e)),
      })
    } else if (coveringRoot) {
      onChange({ roots, excludes: [...excludes, path] })
    }
  }

  // What the backup reads: the box's lines, then the tree's unticked folders
  // (as getEffectiveExcludeList in App.jsx puts them together).
  const lines = patterns === null ? null
    : [...patterns.map((l) => l.trim()).filter(Boolean), ...excludes]
  const ctx = { roots, excludes, picks, allRoots, lines }
  const stateMemo = new Map()
  // A row's tick; a ticked folder reads part-ticked when a row shown below
  // it is not ticked.
  const rowState = (node) => {
    const key = normPath(node.path)
    if (stateMemo.has(key)) return stateMemo.get(key)
    stateMemo.set(key, true) // guards against a listing that holds itself
    let s = shownState(node.path, !!node.is_dir, ctx)
    if (s === true && node.is_dir && lines !== null) {
      const kids = childrenByPath[key]
      if (Array.isArray(kids) && kids.some((k) => rowState(k) !== true)) s = 'mixed'
    }
    stateMemo.set(key, s)
    return s
  }

  const checkedItems = new Map()
  // Fluent only needs entries for rendered items; walk everything currently
  // loaded so every visible row gets an explicit (non-default) state.
  Object.entries(childrenByPath).forEach(([, kids]) => {
    if (Array.isArray(kids)) kids.forEach((k) => { if (!checkedItems.has(k.path)) checkedItems.set(k.path, rowState(k)) })
  })

  const renderNode = (node) => {
    const key = normPath(node.path)
    const kids = childrenByPath[key]
    const isBranch = node.is_dir
    const Icon = node.is_dir ? Folder20Regular : Document20Regular

    return (
      <TreeItem key={node.path} value={node.path} itemType={isBranch ? 'branch' : 'leaf'}>
        <TreeItemLayout iconBefore={<Icon />}>{node.hidden ? <span style={{ opacity: 0.6 }}>{node.name}</span> : node.name}</TreeItemLayout>
        {isBranch && (
          <Tree>
            {kids === 'loading' && (
              <TreeItem value={node.path + '\u0000loading'} itemType="leaf">
                <TreeItemLayout selector={null}>
                  <Spinner size="tiny" label={t('dirTreeLoading')} />
                </TreeItemLayout>
              </TreeItem>
            )}
            {kids === 'error' && (
              <TreeItem value={node.path + '\u0000error'} itemType="leaf">
                <TreeItemLayout selector={null}>{t('dirTreeUnreadable')}</TreeItemLayout>
              </TreeItem>
            )}
            {Array.isArray(kids) && kids.length === 0 && (
              <TreeItem value={node.path + '\u0000empty'} itemType="leaf">
                <TreeItemLayout selector={null}>{t('dirTreeEmpty')}</TreeItemLayout>
              </TreeItem>
            )}
            {Array.isArray(kids) && kids.map((child) => renderNode(child))}
          </Tree>
        )}
      </TreeItem>
    )
  }

  const rootEntries = childrenByPath[''] // ListDirectory("") result
  const treeRoots = Array.isArray(rootEntries) ? rootEntries : []

  // Select All / None — Explorer's own convention of a checkbox in the list's
  // header row. Only top-level directories are eligible to become roots (see
  // this file's doc comment), so "all" means every top-level directory, not
  // every rendered row. Tri-state (indeterminate) when some but not all are.
  const topLevelDirs = treeRoots.filter((n) => n.is_dir)
  const topLevelStates = topLevelDirs.map((n) => rowState(n))
  const allChecked = topLevelDirs.length > 0 && topLevelStates.every((s) => s === true)
  const noneChecked = topLevelStates.every((s) => s === false)
  const selectAllRef = useRef(null)
  useEffect(() => {
    if (selectAllRef.current) selectAllRef.current.indeterminate = !allChecked && !noneChecked
  }, [allChecked, noneChecked])

  // Back to the scroll position kept in `view`, once, when drawn again with
  // the kept rows.
  const scrollRef = useRef(null)
  useLayoutEffect(() => {
    if (view && view.scrollTop && scrollRef.current) scrollRef.current.scrollTop = view.scrollTop
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  const handleSelectAll = (e) => {
    if (e.target.checked) {
      onChange({ roots: topLevelDirs.map((n) => n.path), excludes: [], picks: [] })
    } else {
      onChange({ roots: [], excludes: [], picks: [] })
    }
  }

  return (
    <div style={{ border: '1px solid var(--bd-d0d0d0, #d0d0d0)', borderRadius: 4, overflow: 'hidden' }}>
      {topLevelDirs.length > 0 && (
        <label style={{
          display: 'flex', alignItems: 'center', gap: '8px', padding: '6px 10px',
          backgroundColor: 'var(--bg-f0f0f0, #f0f0f0)', borderBottom: '1px solid var(--bd-d0d0d0, #d0d0d0)', fontWeight: 600,
          fontSize: '13px', color: 'var(--fg-555555, #555)', cursor: 'pointer',
        }}>
          <input ref={selectAllRef} type="checkbox" checked={allChecked} onChange={handleSelectAll} />
          {t('selectAllEntries')}
        </label>
      )}
      <div
        ref={scrollRef}
        onScroll={(e) => { if (view) view.scrollTop = e.currentTarget.scrollTop }}
        style={{ maxHeight: 290, overflow: 'auto', padding: '4px 0' }}
      >
        {rootEntries === 'loading' && (
          <div style={{ padding: 12 }}>
            <Spinner size="tiny" label={t('dirTreeLoadingDrives')} />
          </div>
        )}
        {rootEntries === 'error' && <div style={{ padding: 12, color: 'var(--fg-b91c1c, #b91c1c)' }}>{t('dirTreeDrivesError')}</div>}
        {treeRoots.length > 0 && (
          <Tree
            aria-label={t('dirTreeAria')}
            selectionMode="multiselect"
            openItems={openItems}
            onOpenChange={handleOpenChange}
            checkedItems={checkedItems}
            onCheckedChange={handleCheckedChange}
          >
            {treeRoots.map((node) => renderNode(node))}
          </Tree>
        )}
      </div>
    </div>
  )
}
