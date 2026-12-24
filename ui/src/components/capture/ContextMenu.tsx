import { cx } from '@mustardseednetworks/ui-shared/cx';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';

export interface MenuItem {
  label: string;
  onSelect: () => void;
  disabled?: boolean;
}

export interface MenuGroup {
  /** Wireshark's submenu name, shown as the group heading ("Apply as Filter"). */
  heading?: string;
  items: MenuItem[];
}

interface ContextMenuProps {
  /** Viewport coordinates the menu opens at. */
  x: number;
  y: number;
  label: string;
  groups: MenuGroup[];
  onClose: () => void;
}

const MARGIN = 8;

/**
 * A right-click menu. Wireshark nests these as submenus; flat headed groups
 * read the same and still work on a touch screen, where hover-to-open does not.
 */
export function ContextMenu({ x, y, label, groups, onClose }: ContextMenuProps) {
  const ref = useRef<HTMLDivElement>(null);
  const [position, setPosition] = useState({ left: x, top: y });

  useLayoutEffect(() => {
    const menu = ref.current;
    if (!menu) return;
    const { width, height } = menu.getBoundingClientRect();
    setPosition({
      left: Math.max(MARGIN, Math.min(x, window.innerWidth - width - MARGIN)),
      top: Math.max(MARGIN, Math.min(y, window.innerHeight - height - MARGIN)),
    });
    menu.querySelector<HTMLButtonElement>('[role="menuitem"]:not([disabled])')?.focus();
  }, [x, y]);

  useEffect(() => {
    const close = (event: Event) => {
      if (!ref.current?.contains(event.target as Node)) onClose();
    };
    document.addEventListener('pointerdown', close);
    window.addEventListener('blur', onClose);
    window.addEventListener('resize', onClose);
    return () => {
      document.removeEventListener('pointerdown', close);
      window.removeEventListener('blur', onClose);
      window.removeEventListener('resize', onClose);
    };
  }, [onClose]);

  const onKeyDown = (event: React.KeyboardEvent) => {
    const items = [
      ...(ref.current?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not([disabled])') ??
        []),
    ];
    const current = items.indexOf(document.activeElement as HTMLButtonElement);
    const move = (index: number) => items[(index + items.length) % items.length]?.focus();
    if (event.key === 'Escape' || event.key === 'Tab') {
      event.preventDefault();
      onClose();
    } else if (event.key === 'ArrowDown') {
      event.preventDefault();
      move(current + 1);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      move(current - 1);
    } else if (event.key === 'Home') {
      event.preventDefault();
      move(0);
    } else if (event.key === 'End') {
      event.preventDefault();
      move(items.length - 1);
    }
  };

  return (
    <div
      ref={ref}
      role="menu"
      aria-label={label}
      tabIndex={-1}
      onKeyDown={onKeyDown}
      data-testid="capture-context-menu"
      className="fixed z-50 max-h-[80vh] min-w-56 overflow-y-auto rounded-md border border-surface-border bg-surface-raised py-1 text-xs shadow-lg"
      style={position}
    >
      {groups.map((group, groupIndex) => (
        <fieldset
          key={group.heading ?? groupIndex}
          aria-label={group.heading}
          className={cx(
            'm-0 border-0 p-0',
            groupIndex > 0 && 'mt-1 border-t border-surface-border pt-1',
          )}
        >
          {group.heading && (
            <div className="px-3 pb-0.5 pt-1 font-semibold text-text-muted" aria-hidden="true">
              {group.heading}
            </div>
          )}
          {group.items.map((item) => (
            // raw-control: a right-click menu item; the menu owns the focus and hover styling.
            <button
              key={item.label}
              type="button"
              role="menuitem"
              disabled={item.disabled}
              onClick={() => {
                item.onSelect();
                onClose();
              }}
              className="block w-full px-3 py-1 text-left text-text-primary hover:bg-surface-hover focus:bg-brand-primary focus:text-on-brand focus:outline-none disabled:text-text-disabled"
            >
              {item.label}
            </button>
          ))}
        </fieldset>
      ))}
    </div>
  );
}
