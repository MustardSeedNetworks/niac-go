import { useEffect } from 'react';

interface CaptureShortcuts {
  /** A menu of the workspace's own is open and owns the keyboard. */
  suspended: boolean;
  focusFilter: () => void;
  followStream: () => void;
  /** Move the packet selection by one: +1 next, -1 previous. */
  step: (by: 1 | -1) => void;
  conversationStep: (by: 1 | -1) => void;
}

function isTyping(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
  );
}

/**
 * Wireshark's window-wide shortcuts: Ctrl+/ to the display filter, Ctrl+↑/↓
 * (or F7/F8) between packets, Ctrl+, and Ctrl+. through the conversation,
 * Ctrl+Alt+Shift+T/U to follow the stream. Ctrl, never Cmd: on macOS Cmd with
 * arrows, comma and full stop belong to the browser, and Wireshark binds Ctrl
 * there too. A dialog on top takes the keyboard, as it does in Wireshark.
 */
export function useCaptureShortcuts({
  suspended,
  focusFilter,
  followStream,
  step,
  conversationStep,
}: CaptureShortcuts) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const ctrl = event.ctrlKey && !event.metaKey;
      if (document.querySelector('[role="dialog"]')) return;
      if (ctrl && event.key === '/') {
        event.preventDefault();
        focusFilter();
        return;
      }
      if (suspended || isTyping(event.target)) return;
      const follow = ctrl && event.altKey && event.shiftKey && /^Key[TU]$/.test(event.code);
      const actions: [boolean, () => void][] = [
        [follow, followStream],
        [(ctrl && event.key === 'ArrowDown') || event.key === 'F8', () => step(1)],
        [(ctrl && event.key === 'ArrowUp') || event.key === 'F7', () => step(-1)],
        [ctrl && event.key === '.', () => conversationStep(1)],
        [ctrl && event.key === ',', () => conversationStep(-1)],
      ];
      const action = actions.find(([matches]) => matches);
      if (action) {
        event.preventDefault();
        action[1]();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [conversationStep, focusFilter, followStream, step, suspended]);
}
