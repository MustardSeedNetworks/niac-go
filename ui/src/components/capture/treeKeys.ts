import { ancestorPaths, type NodePath, type VisibleRow } from '../../utils/dissection';

export type TreeAction =
  | { type: 'select'; path: NodePath }
  | { type: 'toggle'; row: VisibleRow }
  | { type: 'subtree'; path: NodePath; open: boolean }
  | { type: 'all'; open: boolean }
  | { type: 'menu' };

interface KeyPress {
  key: string;
  ctrl: boolean;
  shift: boolean;
}

/**
 * What a key does in the packet details tree, following Wireshark: arrows
 * move and open/close, Shift+→/← the whole subtree, ⌘/Ctrl+→/← every subtree
 * (`ctrl` is the platform's primary modifier; see shortcuts.ts).
 */
export function treeKeyAction(
  press: KeyPress,
  rows: VisibleRow[],
  selected: NodePath | null,
): TreeAction | null {
  const index = rows.findIndex((row) => row.path === selected);
  const row = rows[index];
  const to = (target: VisibleRow | undefined): TreeAction | null =>
    target ? { type: 'select', path: target.path } : null;

  if (press.key === 'ContextMenu' || (press.shift && press.key === 'F10')) return { type: 'menu' };
  if (press.ctrl && (press.key === 'ArrowRight' || press.key === 'ArrowLeft')) {
    return { type: 'all', open: press.key === 'ArrowRight' };
  }
  switch (press.key) {
    case 'ArrowDown':
      return to(rows[Math.min(rows.length - 1, index + 1)]);
    case 'ArrowUp':
      return to(rows[Math.max(0, index - 1)]);
    case 'Home':
      return to(rows[0]);
    case 'End':
      return to(rows.at(-1));
    case 'ArrowRight':
      return row ? openRight(row, rows[index + 1], press.shift) : null;
    case 'ArrowLeft':
      return row ? closeLeft(row, press.shift) : null;
    case 'Enter':
    case ' ':
      return row?.expandable ? { type: 'toggle', row } : null;
    default:
      return null;
  }
}

function openRight(
  row: VisibleRow,
  next: VisibleRow | undefined,
  shift: boolean,
): TreeAction | null {
  if (shift) return { type: 'subtree', path: row.path, open: true };
  if (row.expandable && !row.expanded) return { type: 'toggle', row };
  return row.expanded && next ? { type: 'select', path: next.path } : null;
}

function closeLeft(row: VisibleRow, shift: boolean): TreeAction | null {
  if (shift) return { type: 'subtree', path: row.path, open: false };
  if (row.expanded) return { type: 'toggle', row };
  const parent = ancestorPaths(row.path).at(-1);
  return parent ? { type: 'select', path: parent } : null;
}
