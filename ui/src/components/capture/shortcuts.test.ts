import { describe, expect, it } from 'vitest';
import { captureCommand, type KeyLike, shortcutLabels } from './shortcuts';

const key = (k: string, mods: Partial<KeyLike> = {}): KeyLike => ({
  key: k,
  code: mods.code,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  shiftKey: false,
  ...mods,
});

describe("Wireshark's window shortcuts", () => {
  it.each([
    // Qt's Ctrl is ⌘ on macOS: Wireshark's Mac bindings, which also reach the page.
    ['⌘↓ on macOS', key('ArrowDown', { metaKey: true }), true, 'nextPacket'],
    ['⌘↑ on macOS', key('ArrowUp', { metaKey: true }), true, 'previousPacket'],
    ['⌘/ on macOS', key('/', { metaKey: true }), true, 'focusFilter'],
    [
      '⌥⇧⌘T on macOS',
      key('T', { metaKey: true, altKey: true, shiftKey: true, code: 'KeyT' }),
      true,
      'followStream',
    ],
    // macOS keeps ⌃+arrows for Mission Control; they must not be what the page waits for.
    ['⌃↓ on macOS is not a binding', key('ArrowDown', { ctrlKey: true }), true, null],
    // The browser owns ⌘, and ⌘. on macOS, so the conversation stays on ⌃.
    ['⌃. on macOS', key('.', { ctrlKey: true }), true, 'nextInConversation'],
    ['⌃, on macOS', key(',', { ctrlKey: true }), true, 'previousInConversation'],
    ['⌘, on macOS is left to the browser', key(',', { metaKey: true }), true, null],
    ['Ctrl+↓ elsewhere', key('ArrowDown', { ctrlKey: true }), false, 'nextPacket'],
    ['Ctrl+/ elsewhere', key('/', { ctrlKey: true }), false, 'focusFilter'],
    [
      'Ctrl+Alt+Shift+U elsewhere',
      key('U', { ctrlKey: true, altKey: true, shiftKey: true, code: 'KeyU' }),
      false,
      'followStream',
    ],
    ['Ctrl+. elsewhere', key('.', { ctrlKey: true }), false, 'nextInConversation'],
    ['Meta+↓ elsewhere is not a binding', key('ArrowDown', { metaKey: true }), false, null],
    ['a bare / focuses the filter anywhere', key('/'), false, 'focusFilter'],
    ['plain ↓ is the list’s, not the window’s', key('ArrowDown'), true, null],
  ] as const)('%s', (_, press, mac, expected) => {
    expect(captureCommand(press, mac)).toBe(expected);
  });

  it('labels keys in each platform’s notation', () => {
    expect(shortcutLabels(true)).toMatchObject({ next: '⌘↓', filter: '⌘/', follow: '⌥⇧⌘T' });
    expect(shortcutLabels(false)).toMatchObject({ next: 'Ctrl+↓', filter: 'Ctrl-/' });
  });
});
