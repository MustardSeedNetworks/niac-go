import { describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { type ContextMenuCtx, contextMenuItems } from './contextMenuItems';

function ctx(expandedGroups: ReadonlySet<string>, collapseGroup = vi.fn()): ContextMenuCtx {
  return {
    t: i18n.getFixedT(null, 'pages'),
    edges: [],
    hideDevice: vi.fn(),
    navigate: vi.fn(),
    setFocusedNodeId: vi.fn(),
    setSelectedDevice: vi.fn(),
    devices: null,
    handleResetLayout: vi.fn(),
    handleExport: vi.fn(),
    copyToClipboard: vi.fn(),
    expandedGroups,
    collapseGroup,
  };
}

const target = { kind: 'node', nodeId: 'ACC-SW-01' } as const;

describe('contextMenuItems collapse', () => {
  it('offers to collapse the clients of a device whose group is open', () => {
    const collapse = vi.fn();
    const item = contextMenuItems(target, ctx(new Set(['group:ACC-SW-01']), collapse)).find(
      (entry) => entry.key === 'collapse-group',
    );
    expect(item?.label).toBe('Collapse clients');
    item?.onSelect();
    expect(collapse).toHaveBeenCalledWith('group:ACC-SW-01');
  });

  it('offers nothing to collapse when the device has no open group', () => {
    const keys = contextMenuItems(target, ctx(new Set(['group:OTHER']))).map((entry) => entry.key);
    expect(keys).not.toContain('collapse-group');
  });
});
