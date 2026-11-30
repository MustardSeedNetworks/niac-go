import { useEffect } from 'react';
import { type CaptureCommand, captureCommand, isMacPlatform, primary } from './shortcuts';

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
 * Wireshark's window-wide shortcuts (see shortcuts.ts for the bindings and
 * why they differ on macOS). A dialog on top takes the keyboard, as it does in
 * Wireshark, and a field being typed in keeps every key but the filter's.
 */
export function useCaptureShortcuts({
  suspended,
  focusFilter,
  followStream,
  step,
  conversationStep,
}: CaptureShortcuts) {
  useEffect(() => {
    const mac = isMacPlatform();
    const onKey = (event: KeyboardEvent) => {
      if (document.querySelector('[role="dialog"]')) return;
      const command = captureCommand(event, mac);
      if (!command) return;
      const typing = isTyping(event.target);
      // A bare "/" is text while typing; the modified one still jumps.
      if (command === 'focusFilter' && typing && !primary(event, mac)) return;
      if (command !== 'focusFilter' && (suspended || typing)) return;
      event.preventDefault();
      const actions: Record<CaptureCommand, () => void> = {
        focusFilter,
        followStream,
        nextPacket: () => step(1),
        previousPacket: () => step(-1),
        nextInConversation: () => conversationStep(1),
        previousInConversation: () => conversationStep(-1),
      };
      actions[command]();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [conversationStep, focusFilter, followStream, step, suspended]);
}
