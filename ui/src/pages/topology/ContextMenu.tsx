import { type MouseEvent as ReactMouseEvent, useCallback, useState } from 'react';

/**
 * ContextMenu is the small popover shown on right-click of a node,
 * edge, or canvas in TopologyPage. Each action is a button; clicking
 * an action invokes the handler and the parent closes the menu via
 * the supplied onClose. Click outside / Esc are handled by the page
 * (one overlay listener catches every dismiss case rather than each
 * menu installing its own).
 *
 * Positioning uses absolute placement from the parent (the canvas
 * div). The parent passes the event's clientX/clientY adjusted for
 * the canvas's bounding rect so the menu pops where the user clicked.
 *
 * No external dep — niac doesn't ship Headless UI and a 60-line
 * absolute-positioned div with role="menu" is sufficient for the
 * three menus this needs. Keyboard navigation is intentionally not
 * implemented since right-click without pointer doesn't have a
 * common keyboard equivalent in this UI.
 */

export interface ContextMenuItem {
  /** Stable key for React list reconciliation. */
  key: string;
  /** Visible label. */
  label: string;
  /** Optional muted sub-label (e.g. shortcut hint or supporting info). */
  hint?: string;
  /** Action to run on click. The parent closes the menu after. */
  onSelect: () => void;
  /** Render as a destructive (red) item — used for Hide / Clear ops. */
  destructive?: boolean;
  /** Disable the item (greyed out, no click). */
  disabled?: boolean;
  /** Insert a separator BEFORE this item (instead of rendering an item). */
  separatorBefore?: boolean;
}

interface Props {
  /** Anchor x/y in the parent's coordinate space (clientX - rect.left). */
  x: number;
  y: number;
  items: ContextMenuItem[];
  onClose: () => void;
}

// Conservative width estimate for first-paint clamping. The actual
// width gets measured on mount and replaces this for subsequent
// reflows, but the menu still needs SOME number on the very first
// render before the layout effect has a chance to read offsetWidth.
const INITIAL_MENU_WIDTH = 200;
const INITIAL_MENU_HEIGHT = 32; // approx one item — favours opening downward on first render

export function ContextMenu({ x, y, items, onClose }: Props) {
  // Measured dimensions seed from conservative defaults so the first
  // render has values to clamp with; the ref callback below
  // overwrites them once React commits the menu div. Replaces the
  // old hard-coded MENU_HEIGHT=220 which over-clamped small (2-item)
  // pane menus from the bottom edge while under-clamping potential
  // future 10-item menus that would overflow.
  const [size, setSize] = useState<{ w: number; h: number }>({
    w: INITIAL_MENU_WIDTH,
    h: INITIAL_MENU_HEIGHT,
  });

  // Ref callback measures the rendered div as soon as React commits
  // it. Using a callback ref (instead of useLayoutEffect + useRef)
  // sidesteps the exhaustive-deps lint complaint about passing the
  // `items` prop as a dep — React fires the callback exactly when
  // the element mounts. setSize's callback form bails out when the
  // dimensions haven't changed, so re-renders with the same items
  // are a no-op.
  const menuRef = useCallback((el: HTMLDivElement | null) => {
    if (!el) return;
    const next = { w: el.offsetWidth, h: el.offsetHeight };
    setSize((prev) => (prev.w === next.w && prev.h === next.h ? prev : next));
  }, []);

  const handleItemClick = (e: ReactMouseEvent, item: ContextMenuItem) => {
    e.stopPropagation();
    if (item.disabled) return;
    item.onSelect();
    onClose();
  };

  // Clamp the menu inside the viewport. Without this, right-clicking
  // a node near the right edge of the canvas would push the menu
  // off-screen — operators interpret that as "menu broken" when it's
  // actually just rendered at x=clientX with no room.
  const vw = typeof window !== 'undefined' ? window.innerWidth : 0;
  const vh = typeof window !== 'undefined' ? window.innerHeight : 0;
  const clampedX = vw > 0 && x + size.w > vw ? Math.max(0, vw - size.w - 8) : x;
  const clampedY = vh > 0 && y + size.h > vh ? Math.max(0, vh - size.h - 8) : y;

  return (
    <div
      ref={menuRef}
      // Position-fixed in viewport space — coords come straight from
      // the triggering event's clientX/clientY (then clamped above
      // to keep the menu fully on-screen). z-index bumped to
      // [9999] because the topology page sits inside a stacking
      // context (the Card chrome creates one) and z-50 lost to
      // ReactFlow's own overlay elements in earlier versions.
      className="fixed z-[9999] min-w-[180px] rounded-md border border-surface-border bg-surface-base/95 py-compact text-xs text-text-primary shadow-xl backdrop-blur"
      style={{ left: clampedX, top: clampedY }}
      // Stop right-click on the menu itself from re-opening the pane
      // menu through ReactFlow's onPaneContextMenu.
      onContextMenu={(e) => e.preventDefault()}
      role="menu"
    >
      {items.map((item, idx) => (
        <div key={item.key}>
          {item.separatorBefore && idx > 0 && (
            <hr className="my-1 h-px border-0 bg-surface-hover" />
          )}
          {/* raw-control: a right-click menu item; the menu owns the focus and hover styling. */}
          <button
            type="button"
            role="menuitem"
            disabled={item.disabled}
            onClick={(e) => handleItemClick(e, item)}
            className={`flex w-full items-center justify-between gap-default px-3 py-compact-md text-left transition-colors ${
              item.disabled
                ? 'text-text-disabled cursor-not-allowed'
                : item.destructive
                  ? 'text-status-error-strong hover:bg-status-error/15 hover:text-status-error-strong'
                  : 'hover:bg-surface-hover hover:text-text-primary'
            }`}
          >
            <span>{item.label}</span>
            {item.hint && <span className="text-xs text-text-muted">{item.hint}</span>}
          </button>
        </div>
      ))}
    </div>
  );
}
