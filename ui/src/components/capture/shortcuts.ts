/**
 * Wireshark's key bindings, as its Qt main window declares them (Ctrl+↓/↑
 * next/previous packet, Ctrl+→/← expand/collapse all, Ctrl+. and Ctrl+,
 * through the conversation, Ctrl+/ to the display filter, Ctrl+Alt+Shift+T/U
 * to follow a stream). Qt's Ctrl is ⌘ on macOS, so a Mac Wireshark user
 * presses ⌘ — and that is also what reaches a web page there: macOS keeps
 * ⌃+arrows for Mission Control and Spaces and never delivers them.
 *
 * Two of Wireshark's Mac bindings belong to the browser instead (⌘, opens its
 * settings, ⌘. stops a load), so on macOS the conversation steps stay on ⌃,
 * which macOS leaves free for those keys. A bare "/" also focuses the filter,
 * as search fields do across the web, for anyone whose browser keeps ⌘/.
 */

export interface KeyLike {
  key: string;
  code?: string;
  ctrlKey: boolean;
  metaKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
}

export function isMacPlatform(): boolean {
  const platform =
    (navigator as Navigator & { userAgentData?: { platform?: string } }).userAgentData?.platform ??
    navigator.platform;
  return /mac|iphone|ipad/i.test(platform);
}

/** Wireshark's primary modifier: ⌘ on macOS, Ctrl elsewhere, and not both. */
export function primary(event: KeyLike, mac: boolean): boolean {
  return mac ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey;
}

/** The modifier for the conversation steps: ⌃ everywhere, never ⌘. */
function conversationModifier(event: KeyLike): boolean {
  return event.ctrlKey && !event.metaKey;
}

export type CaptureCommand =
  | 'focusFilter'
  | 'nextPacket'
  | 'previousPacket'
  | 'nextInConversation'
  | 'previousInConversation'
  | 'followStream';

/** The window-wide command a key press asks for, or null. */
export function captureCommand(event: KeyLike, mac: boolean): CaptureCommand | null {
  const mod = primary(event, mac);
  if (event.key === '/' && (mod || !(event.ctrlKey || event.metaKey || event.altKey))) {
    return 'focusFilter';
  }
  if (mod && event.altKey && event.shiftKey && /^Key[TU]$/.test(event.code ?? '')) {
    return 'followStream';
  }
  if (mod && !event.altKey && event.key === 'ArrowDown') return 'nextPacket';
  if (mod && !event.altKey && event.key === 'ArrowUp') return 'previousPacket';
  if (conversationModifier(event) && event.key === '.') return 'nextInConversation';
  if (conversationModifier(event) && event.key === ',') return 'previousInConversation';
  return null;
}

/** Key names for tooltips and help, in the platform's own notation. */
export function shortcutLabels(mac: boolean) {
  const mod = mac ? '⌘' : 'Ctrl+';
  return {
    next: `${mod}↓`,
    previous: `${mod}↑`,
    expandAll: `${mod}→`,
    collapseAll: `${mod}←`,
    filter: mac ? '⌘/' : 'Ctrl-/',
    follow: mac ? '⌥⇧⌘T' : 'Ctrl+Alt+Shift+T',
  };
}
