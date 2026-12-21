// The keys of a text box with a list of choices under it (an ARIA combobox,
// as the Restore page's Backup ID box): focus stays in the box and the list's
// marked choice moves, as in the system's own combo boxes.
//
// state: { open, active, count }; active is the marked choice's index, -1
// for none (the typing point is in the box). Returns the new state and
// pick, the index chosen (Enter), or null when the key is not the list's
// (it then does what it does in a text box).
export function comboKey(e, { open, active, count }) {
  if (count === 0) return null
  const last = count - 1
  switch (e.key) {
    case 'ArrowDown':
      if (!open) return { open: true, active: e.altKey ? -1 : 0 }
      if (e.altKey) return { open, active }
      return { open, active: Math.min(active + 1, last) }
    case 'ArrowUp':
      if (!open) return e.altKey ? null : { open: true, active: last }
      if (e.altKey) return { open: false, active: -1 }
      return { open, active: Math.max(active - 1, -1) }
    case 'Enter':
      if (!open || active < 0) return null
      return { open: false, active: -1, pick: active }
    case 'Escape':
      if (!open) return null
      return { open: false, active: -1 }
    case 'Tab':
      if (!open) return null
      return { open: false, active: -1, keepDefault: true }
    default:
      return null
  }
}
