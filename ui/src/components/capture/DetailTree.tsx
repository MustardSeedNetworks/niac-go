import { cx } from '@mustardseednetworks/ui-shared/cx';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { type RefObject, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { iconSizes } from '../../constants/sizes';
import type { NodePath, VisibleRow } from '../../utils/dissection';

interface DetailTreeProps {
  rows: VisibleRow[];
  selectedPath: NodePath | null;
  onSelect: (path: NodePath) => void;
  onToggle: (row: VisibleRow) => void;
  onContextMenu: (path: NodePath, x: number, y: number) => void;
  onKeyDown: (event: React.KeyboardEvent) => void;
  treeRef: RefObject<HTMLDivElement | null>;
  emptyText: string;
}

/**
 * The packet details pane: Wireshark's expandable protocol tree. One line per
 * layer or field; selecting a line highlights its bytes in the hex pane.
 * Keyboard handling is the workspace's, which also drives expand/collapse all.
 */
export function DetailTree({
  rows,
  selectedPath,
  onSelect,
  onToggle,
  onContextMenu,
  onKeyDown,
  treeRef,
  emptyText,
}: DetailTreeProps) {
  const { t } = useTranslation('pages');

  // The selected line holds the tab stop; keep focus on it as it moves.
  useEffect(() => {
    if (!selectedPath) return;
    const item = treeRef.current?.querySelector<HTMLElement>(
      `[data-path="${CSS.escape(selectedPath)}"]`,
    );
    item?.scrollIntoView({ block: 'nearest' });
    if (treeRef.current?.contains(document.activeElement)) item?.focus();
  }, [selectedPath, treeRef]);

  if (rows.length === 0) {
    return <p className="p-3 text-xs text-text-muted">{emptyText}</p>;
  }

  return (
    <div
      ref={treeRef}
      role="tree"
      aria-label={t('capture.tree.label')}
      className="h-full overflow-auto py-0.5 font-mono text-xs"
      data-testid="packet-detail-tree"
    >
      {rows.map((row, index) => {
        const selected = row.path === selectedPath;
        const tabStop = selectedPath ? selected : index === 0;
        return (
          <div
            key={row.path}
            role="treeitem"
            tabIndex={tabStop ? 0 : -1}
            onKeyDown={onKeyDown}
            aria-level={row.depth + 1}
            aria-expanded={row.expandable ? row.expanded : undefined}
            aria-selected={selected}
            data-path={row.path}
            data-field={row.node.field}
            onClick={() => onSelect(row.path)}
            onDoubleClick={() => row.expandable && onToggle(row)}
            onContextMenu={(event) => {
              event.preventDefault();
              onSelect(row.path);
              onContextMenu(row.path, event.clientX, event.clientY);
            }}
            className={cx(
              'flex cursor-default items-center whitespace-pre pr-2 focus:outline-none focus-visible:outline-1 focus-visible:-outline-offset-1 focus-visible:outline-text-primary',
              selected
                ? 'bg-brand-primary text-on-brand'
                : 'text-text-primary hover:bg-surface-hover',
            )}
            style={{ paddingLeft: `${row.depth * 1.1 + 0.25}rem` }}
          >
            {row.expandable ? (
              // raw-control: the glyph inside a row that is already the focus target.
              <button
                type="button"
                tabIndex={-1}
                aria-hidden="true"
                onClick={(event) => {
                  event.stopPropagation();
                  onSelect(row.path);
                  onToggle(row);
                }}
                className="flex-shrink-0 rounded-sm p-px"
              >
                {row.expanded ? (
                  <ChevronDown className={iconSizes.sm} />
                ) : (
                  <ChevronRight className={iconSizes.sm} />
                )}
              </button>
            ) : (
              <span className={cx(iconSizes.sm, 'flex-shrink-0')} />
            )}
            <span className="ml-0.5">{row.node.label}</span>
          </div>
        );
      })}
    </div>
  );
}
