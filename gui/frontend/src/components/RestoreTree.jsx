import { Tree, TreeItem, TreeItemLayout } from '@fluentui/react-components'
import { Folder20Regular, Document20Regular } from '@fluentui/react-icons'
import { useTranslation } from '../i18n/i18nContext'
import { rowState } from './restoreSelection'
import { rowLabel } from './restoreTree.js'

// Rows of one folder shown at a time; more come with "Show n more", so a
// folder holding tens of thousands of files cannot freeze the page.
export const TREE_PAGE = 1000

// A row that is a note ("Loading...", "Show n more"), not an entry: its value
// holds a character no path has.
const NOTE = '\u0000'

// The restore file chooser, built like the backup folder tree (DirectoryTree):
// a Fluent tree, so the keyboard works the same: Up and Down move, Right
// opens a folder or goes into it, Left closes it or goes to the folder
// above, Home and End go to the first and last row, Space ticks, Enter opens.
//   childrenByDir  folder path ('' = top) -> its listed entries
//   expanded       the open folders (paths)
//   selected       the ticked paths (restoreSelection.js)
//   moreShown      folder path -> how many of its rows are shown
//   onOpen(path, open), onToggle(path), onShowMore(path, n)
//   rowTitle(entry) the row's tooltip; formatSize(bytes) a file's size
export default function RestoreTree({ childrenByDir, expanded, selected, moreShown, onOpen, onToggle, onShowMore, rowTitle, formatSize }) {
  const { t } = useTranslation()
  const tl = (key, fallback) => { const v = t(key); return v === key ? fallback : v }
  const checked = new Map()

  const note = (value, text) => (
    <TreeItem key={value} value={value} itemType="leaf">
      <TreeItemLayout selector={null}>{text}</TreeItemLayout>
    </TreeItem>
  )

  const renderChildren = (path) => {
    const list = childrenByDir.get(path)
    if (!list) return note(path + NOTE + 'loading', tl('snapshotFolderLoading', 'Loading...'))
    if (list.length === 0) return note(path + NOTE + 'empty', t('dirTreeEmpty'))
    const limit = moreShown.get(path) || TREE_PAGE
    const more = Math.min(TREE_PAGE, list.length - limit)
    const showMore = () => onShowMore(path, limit + TREE_PAGE)
    return (
      <>
        {list.slice(0, limit).map((child) => renderNode(child))}
        {list.length > limit && (
          <TreeItem
            key={path + NOTE + 'more'}
            value={path + NOTE + 'more'}
            itemType="leaf"
            onClick={showMore}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault()
                showMore()
              }
            }}
          >
            <TreeItemLayout selector={null}>
              <span style={{ textDecoration: 'underline', cursor: 'pointer' }}>
                {tl('snapshotShowMore', 'Show {n} more').replace('{n}', more.toLocaleString())}
              </span>
              {' '}{tl('snapshotOfTotal', '{shown} of {total} shown').replace('{shown}', limit.toLocaleString()).replace('{total}', list.length.toLocaleString())}
            </TreeItemLayout>
          </TreeItem>
        )}
      </>
    )
  }

  const renderNode = (entry) => {
    checked.set(entry.path, rowState(entry.path, selected))
    const open = entry.is_dir && expanded.has(entry.path)
    const Icon = entry.is_dir ? Folder20Regular : Document20Regular
    return (
      <TreeItem key={entry.path} value={entry.path} itemType={entry.is_dir ? 'branch' : 'leaf'} title={rowTitle(entry)}>
        <TreeItemLayout
          iconBefore={<Icon />}
          aside={entry.is_dir ? undefined : (
            <span style={{ color: 'var(--fg-64748b, #64748b)', fontSize: '12px' }}>{formatSize(entry.size)}</span>
          )}
        >
          {rowLabel(entry)}
        </TreeItemLayout>
        {open && <Tree>{renderChildren(entry.path)}</Tree>}
      </TreeItem>
    )
  }

  // The rows are built first, so every row shown has its state in checked.
  const rows = renderChildren('')
  const openItems = [...expanded]

  return (
    <Tree
      aria-label={tl('restoreTreeAria', 'Files and folders in the snapshot')}
      selectionMode="multiselect"
      openItems={openItems}
      onOpenChange={(_e, data) => {
        if (String(data.value).includes(NOTE)) return
        onOpen(data.value, data.open)
      }}
      checkedItems={checked}
      onCheckedChange={(_e, data) => {
        if (String(data.value).includes(NOTE)) return
        onToggle(data.value)
      }}
    >
      {rows}
    </Tree>
  )
}
