import { describe, expect, it } from 'vitest';
import { goldenPacket } from '../../test/capturePackets';
import { fullTree, nodeKeys, type VisibleRow, visibleRows } from '../../utils/dissection';
import { treeKeyAction } from './treeKeys';

const tree = fullTree(goldenPacket('SNMP'));
const keys = nodeKeys(tree);
// The SNMP layer (path 4) open, nothing else.
const rows: VisibleRow[] = visibleRows(tree, keys, new Set([keys.get('4') ?? '']));
const press = (key: string, mods: { ctrl?: boolean; shift?: boolean } = {}) => ({
  key,
  ctrl: mods.ctrl ?? false,
  shift: mods.shift ?? false,
});

describe('details tree keys, as Wireshark binds them', () => {
  it.each([
    [
      'ArrowDown from Ethernet selects IPv4',
      press('ArrowDown'),
      '1',
      { type: 'select', path: '2' },
    ],
    ['ArrowUp from Ethernet selects Frame', press('ArrowUp'), '1', { type: 'select', path: '0' }],
    ['Home selects the first line', press('Home'), '3', { type: 'select', path: '0' }],
    ['ArrowRight on a closed layer opens it', press('ArrowRight'), '1', { type: 'toggle' }],
    [
      'ArrowRight on an open layer enters it',
      press('ArrowRight'),
      '4',
      { type: 'select', path: '4.0' },
    ],
    ['ArrowLeft on an open layer closes it', press('ArrowLeft'), '4', { type: 'toggle' }],
    [
      'ArrowLeft on a field goes to its layer',
      press('ArrowLeft'),
      '4.1',
      { type: 'select', path: '4' },
    ],
    [
      'Shift+ArrowRight opens the subtree',
      press('ArrowRight', { shift: true }),
      '4',
      { type: 'subtree', path: '4', open: true },
    ],
    [
      'Ctrl+ArrowRight expands everything',
      press('ArrowRight', { ctrl: true }),
      '1',
      { type: 'all', open: true },
    ],
    [
      'Ctrl+ArrowLeft collapses everything',
      press('ArrowLeft', { ctrl: true }),
      '1',
      { type: 'all', open: false },
    ],
    ['Shift+F10 opens the menu', press('F10', { shift: true }), '1', { type: 'menu' }],
    ['other keys do nothing', press('x'), '1', null],
  ] as const)('%s', (_, keyPress, selected, expected) => {
    const action = treeKeyAction(keyPress, rows, selected);
    if (expected === null) expect(action).toBeNull();
    else expect(action).toMatchObject(expected);
  });
});
