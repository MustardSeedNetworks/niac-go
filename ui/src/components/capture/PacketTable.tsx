import { cx } from '@mustardseednetworks/ui-shared/cx';
import { useVirtualWindow } from '@mustardseednetworks/ui-shared/useVirtualWindow';
import { type CSSProperties, type RefObject, useEffect, useLayoutEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { CapturePacket } from '../../api/packet-types';
import { endpoints } from '../../utils/dissection';
import { packetFields } from '../../utils/filter/evaluator';
import { formatPacketTime, type TimeDisplayMode } from '../../utils/time-display';

/** Row height in px: Wireshark's packet list is one dense line per frame. */
export const ROW_HEIGHT = 22;

interface PacketTableProps {
  packets: CapturePacket[];
  /** Captured packets by No., for "since previous captured packet". */
  byNumber: (number: number) => CapturePacket | undefined;
  selectedId: string | null;
  onSelect: (packet: CapturePacket) => void;
  onContextMenu: (packet: CapturePacket, x: number, y: number) => void;
  rowStyle: (packet: CapturePacket) => CSSProperties | undefined;
  timeMode: TimeDisplayMode;
  autoScroll: boolean;
  scrollRef: RefObject<HTMLDivElement | null>;
  gridRef: RefObject<HTMLTableSectionElement | null>;
  onKeyDown: (event: React.KeyboardEvent) => void;
  /** Shown when the filter leaves nothing to list. */
  emptyText: string;
}

const COLUMNS = ['no', 'time', 'source', 'destination', 'protocol', 'length', 'info'] as const;
// Wireshark's default columns: No., Time, Source, Destination, Protocol, Length, Info.
const WIDTHS = ['w-16', 'w-28', 'w-44', 'w-44', 'w-20', 'w-16', ''] as const;
const RIGHT = new Set(['no', 'time', 'length']);

/**
 * The packet list pane: Wireshark's default columns, one colour-ruled line per
 * frame, virtualised so a full buffer scrolls as smoothly as an empty one.
 * The selected row holds the tab stop; the workspace owns the selection and
 * its keys.
 */
export function PacketTable({
  packets,
  byNumber,
  selectedId,
  onSelect,
  onContextMenu,
  rowStyle,
  timeMode,
  autoScroll,
  scrollRef,
  gridRef,
  onKeyDown,
  emptyText,
}: PacketTableProps) {
  const { t } = useTranslation('pages');
  const [viewportHeight, setViewportHeight] = useState(400);
  const headings: Record<(typeof COLUMNS)[number], string> = {
    no: t('capture.list.columns.no'),
    time: t('capture.list.columns.time'),
    source: t('capture.list.columns.source'),
    destination: t('capture.list.columns.destination'),
    protocol: t('capture.list.columns.protocol'),
    length: t('capture.list.columns.length'),
    info: t('capture.list.columns.info'),
  };

  useLayoutEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const observer = new ResizeObserver(([entry]) => {
      if (entry) setViewportHeight(entry.contentRect.height);
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [scrollRef]);

  const { start, end, onScroll } = useVirtualWindow({
    count: packets.length,
    rowHeight: ROW_HEIGHT,
    viewportHeight,
    overscan: 10,
  });

  // Keyed on the newest frame, not the count: once the buffer is full the
  // count stops changing while frames keep arriving.
  const newest = packets.at(-1)?.number;
  useEffect(() => {
    const element = scrollRef.current;
    if (autoScroll && element && newest !== undefined) element.scrollTop = element.scrollHeight;
  }, [autoScroll, newest, scrollRef]);

  // Keep keyboard focus on the selected row as the selection moves.
  useEffect(() => {
    const grid = gridRef.current;
    if (!selectedId || !grid?.contains(document.activeElement)) return;
    grid.querySelector<HTMLElement>(`[data-packet-id="${CSS.escape(selectedId)}"]`)?.focus();
  }, [selectedId, gridRef]);

  const selectedIndex = packets.findIndex((p) => p.id === selectedId);
  // One row takes Tab: the selection, or the first mounted row before there is one.
  const tabStop = selectedIndex >= start && selectedIndex < end ? selectedIndex : start;

  return (
    <div
      ref={scrollRef}
      onScroll={onScroll}
      className="h-full overflow-auto"
      data-testid="packet-list"
    >
      {/* raw-control: rows with a right-click menu and the workspace's own keys, which DataTable does not take */}
      <table
        className="w-full min-w-[62rem] table-fixed border-collapse font-mono text-xs"
        aria-label={t('capture.list.label')}
      >
        <colgroup>
          {WIDTHS.map((width, column) => (
            <col key={COLUMNS[column]} className={width} />
          ))}
        </colgroup>
        <thead className="sticky top-0 z-10 bg-surface-raised text-left font-sans text-text-secondary">
          <tr>
            {COLUMNS.map((column) => (
              <th
                key={column}
                scope="col"
                className={cx(
                  'border-b border-r border-surface-border px-1.5 py-1 font-semibold last:border-r-0',
                  RIGHT.has(column) && 'text-right',
                )}
              >
                {headings[column]}
              </th>
            ))}
          </tr>
        </thead>
        <tbody ref={gridRef}>
          {packets.length === 0 && (
            <tr>
              <td colSpan={COLUMNS.length} className="px-2 py-3 font-sans text-text-muted">
                {emptyText}
              </td>
            </tr>
          )}
          {start > 0 && <tr style={{ height: start * ROW_HEIGHT }} />}
          {packets.slice(start, end).map((packet, offset) => {
            const index = start + offset;
            const selected = index === selectedIndex;
            const { source, destination } = endpoints(packetFields(packet));
            const cells = [
              packet.number,
              formatPacketTime(
                packet,
                timeMode,
                byNumber(packet.number - 1),
                index > 0 ? packets[index - 1] : undefined,
              ),
              source,
              destination,
              packet.protocol,
              packet.length,
              packet.info,
            ];
            return (
              <tr
                key={packet.id}
                aria-selected={selected}
                tabIndex={index === tabStop ? 0 : -1}
                data-packet-id={packet.id}
                data-testid={`packet-row-${packet.number}`}
                onClick={() => onSelect(packet)}
                onKeyDown={onKeyDown}
                onContextMenu={(event) => {
                  event.preventDefault();
                  onSelect(packet);
                  onContextMenu(packet, event.clientX, event.clientY);
                }}
                className={cx(
                  'cursor-default whitespace-nowrap focus:outline-none focus-visible:outline-1 focus-visible:-outline-offset-1 focus-visible:outline-text-primary',
                  selected && 'bg-brand-primary text-on-brand',
                )}
                style={{ height: ROW_HEIGHT, ...(selected ? undefined : rowStyle(packet)) }}
              >
                {cells.map((value, column) => (
                  <td
                    key={COLUMNS[column]}
                    className={cx(
                      'overflow-hidden text-ellipsis whitespace-pre px-1.5',
                      RIGHT.has(COLUMNS[column] ?? '') && 'text-right',
                    )}
                  >
                    {value}
                  </td>
                ))}
              </tr>
            );
          })}
          {end < packets.length && <tr style={{ height: (packets.length - end) * ROW_HEIGHT }} />}
        </tbody>
      </table>
    </div>
  );
}
