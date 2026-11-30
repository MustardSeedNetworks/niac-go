import { useRef } from 'react';

interface PaneSplitterProps {
  label: string;
  /** Size of the pane above, in percent of the workspace. */
  value: number;
  min: number;
  max: number;
  onChange: (value: number) => void;
  /** Height of the container the percentages are of, read when a drag starts. */
  containerHeight: () => number;
}

const KEY_STEP = 5;

/**
 * The bar between two panes. Dragging resizes the pane above, as Wireshark's
 * splitters do; arrow keys move it in steps for keyboard users.
 */
export function PaneSplitter({
  label,
  value,
  min,
  max,
  onChange,
  containerHeight,
}: PaneSplitterProps) {
  const drag = useRef<{ startY: number; startValue: number; height: number } | null>(null);
  const clamp = (next: number) => Math.min(max, Math.max(min, next));

  return (
    <hr
      aria-orientation="horizontal"
      aria-label={label}
      aria-valuenow={Math.round(value)}
      aria-valuemin={min}
      aria-valuemax={max}
      tabIndex={0}
      onPointerDown={(event) => {
        event.currentTarget.setPointerCapture(event.pointerId);
        drag.current = { startY: event.clientY, startValue: value, height: containerHeight() };
      }}
      onPointerMove={(event) => {
        const start = drag.current;
        if (!start || start.height === 0) return;
        onChange(clamp(start.startValue + ((event.clientY - start.startY) / start.height) * 100));
      }}
      onPointerUp={() => {
        drag.current = null;
      }}
      onKeyDown={(event) => {
        if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
          event.preventDefault();
          onChange(clamp(value + (event.key === 'ArrowDown' ? KEY_STEP : -KEY_STEP)));
        }
      }}
      className="m-0 h-1.5 flex-shrink-0 cursor-row-resize touch-none border-y border-surface-border bg-surface-sunken hover:bg-brand-primary/30 focus:outline-none focus-visible:bg-brand-primary/50"
    />
  );
}
