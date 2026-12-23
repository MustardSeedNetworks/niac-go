import { cx } from '@mustardseednetworks/ui-shared/cx';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';

interface HexPaneProps {
  rawData: string;
  /** Frame length on the wire; more than the hex holds when the capture truncated it. */
  frameLength: number;
  /** Bytes of the selected tree line, end exclusive. */
  highlight: [number, number] | null;
  onByteClick: (offset: number) => void;
  bytesPerRow: 8 | 16;
  emptyText: string;
}

function parseHex(hex: string): number[] {
  const clean = hex.replace(/\s/g, '');
  const bytes: number[] = [];
  for (let i = 0; i + 1 < clean.length; i += 2) {
    const byte = Number.parseInt(clean.slice(i, i + 2), 16);
    if (!Number.isNaN(byte)) bytes.push(byte);
  }
  return bytes;
}

const hex2 = (byte: number) => byte.toString(16).padStart(2, '0');
const printable = (byte: number) =>
  byte >= 0x20 && byte <= 0x7e ? String.fromCharCode(byte) : '.';

/**
 * The packet bytes pane, laid out as Wireshark's: a four-digit hex offset, the
 * bytes in two groups of eight, then their ASCII. The selected field's bytes
 * are inverted in both columns, and clicking a byte selects the field it
 * belongs to. The tree carries the same information for assistive tech, so
 * the grid itself is presentational.
 */
export function HexPane({
  rawData,
  frameLength,
  highlight,
  onByteClick,
  bytesPerRow,
  emptyText,
}: HexPaneProps) {
  const { t } = useTranslation('pages');
  const bytes = useMemo(() => parseHex(rawData), [rawData]);

  if (bytes.length === 0) {
    return <p className="p-3 text-xs text-text-muted">{emptyText}</p>;
  }

  const rows: number[] = [];
  for (let offset = 0; offset < bytes.length; offset += bytesPerRow) rows.push(offset);
  const isLit = (index: number) =>
    highlight !== null && index >= highlight[0] && index < highlight[1];
  const half = bytesPerRow / 2;

  const cell = (index: number, text: string, extraClass?: string) => {
    const lit = isLit(index);
    return (
      // raw-control: one byte cell in a monospaced grid, not a labelled action
      <button
        key={index}
        type="button"
        tabIndex={-1}
        onClick={() => onByteClick(index)}
        data-testid={text.length === 2 ? `hex-byte-${index}` : undefined}
        data-highlighted={lit}
        className={cx(
          'cursor-default rounded-none',
          lit ? 'bg-brand-primary text-on-brand' : 'hover:bg-surface-hover',
          extraClass,
        )}
      >
        {text}
      </button>
    );
  };

  // The space after a byte is lit when the selection runs on past it, so a
  // multi-byte field reads as one band, as it does in Wireshark.
  const gap = (index: number, width: string) => (
    <span
      key={`gap-${index}`}
      className={cx(width, isLit(index) && isLit(index + 1) && 'bg-brand-primary')}
    />
  );

  return (
    <div className="flex h-full flex-col" data-testid="packet-bytes">
      <div className="flex-1 overflow-auto px-2 py-1">
        <div aria-hidden="true" className="whitespace-pre font-mono text-xs leading-5">
          {rows.map((offset) => {
            const slice = bytes.slice(offset, offset + bytesPerRow);
            return (
              <div key={offset} className="flex">
                <span className="mr-3 text-text-muted">{offset.toString(16).padStart(4, '0')}</span>
                <span className="mr-3 flex">
                  {Array.from({ length: bytesPerRow }, (_, i) => {
                    const index = offset + i;
                    const byte = slice[i];
                    return [
                      byte === undefined ? (
                        <span key={index} className="w-[2ch]" />
                      ) : (
                        cell(index, hex2(byte), 'w-[2ch]')
                      ),
                      i < bytesPerRow - 1 && gap(index, i === half - 1 ? 'w-[2ch]' : 'w-[1ch]'),
                    ];
                  })}
                </span>
                <span className="flex">
                  {slice.map((byte, i) => [
                    cell(offset + i, printable(byte)),
                    i === half - 1 && i < slice.length - 1 && gap(offset + i, 'w-[1ch]'),
                  ])}
                </span>
              </div>
            );
          })}
        </div>
      </div>
      <p className="border-t border-surface-border px-2 py-0.5 text-xs text-text-muted">
        {bytes.length < frameLength
          ? t('capture.bytes.truncated', { captured: bytes.length, total: frameLength })
          : t('capture.bytes.frame', { count: bytes.length })}
      </p>
    </div>
  );
}
