// What is ticked in the restore file chooser. The selection is a set of
// archive paths ('docs', 'docs/a.txt'; '' is the snapshot's top), each
// restored with everything under it, so a ticked folder covers its whole
// tree. These helpers make the boxes show that, as in a file manager: every
// row under a ticked folder shows ticked, a folder with only part of its tree
// ticked shows part-ticked, and unticking one row under a ticked folder keeps
// the rest of that folder ticked.

import { isClientMeta } from './restoreTree.js'

const under = (root, p) => root === '' || p === root || p.startsWith(root + '/')

// The ticked path that covers path (it or a folder above it), or null.
export function coveringPath(path, selected) {
  for (const s of selected) if (under(s, path)) return s
  return null
}

// true, false or 'mixed' for one row.
export function rowState(path, selected) {
  if (coveringPath(path, selected) !== null) return true
  for (const s of selected) if (path === '' || s.startsWith(path + '/')) return 'mixed'
  return false
}

// The new selection after the row's box is clicked. childrenByDir maps a
// folder's path to its listed entries ({ path }); it holds every folder
// between a ticked folder and a row under it, as the tree had to be opened
// that far to show the row.
export function toggleRow(path, selected, childrenByDir) {
  const next = new Set(selected)
  const cover = coveringPath(path, selected)
  if (cover === null) {
    // Tick: the row now covers its tree, so ticks below it are folded in.
    for (const s of selected) if (under(path, s)) next.delete(s)
    next.add(path)
    return next
  }
  next.delete(cover)
  if (cover === path) return next
  // Untick a row under a ticked folder: the folder's tick is replaced by
  // ticks on every row beside the way down to this one.
  let current = cover
  while (current !== path) {
    const kids = childrenByDir.get(current)
    if (!Array.isArray(kids)) break
    const step = kids.find((k) => under(k.path, path))
    if (!step) break
    // Never this program's own record (restoreTree.js): it is not restored,
    // and alone it was a selection that restored nothing.
    for (const k of kids) if (k.path !== step.path && !isClientMeta(k.path)) next.add(k.path)
    current = step.path
  }
  return next
}
