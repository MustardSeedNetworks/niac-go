import type { GroupNodeData } from '@mustardseednetworks/topology-map';
import { fireEvent, render, screen } from '@testing-library/react';
import { ReactFlowProvider } from '@xyflow/react';
import { I18nextProvider } from 'react-i18next';
import { describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import { TopologyCanvasContext } from './canvasContext';
import { GroupNode } from './GroupNode';

const data: GroupNodeData = {
  rank: 3,
  type: 'workstation',
  parent: 'ACC-SW-01',
  members: ['WS-01', 'WS-02', 'WS-03', 'WS-04'],
};

function renderGroup(visibleNames: ReadonlySet<string> | null, expandGroup = vi.fn()) {
  render(
    <I18nextProvider i18n={i18n}>
      <ReactFlowProvider>
        <TopologyCanvasContext value={{ visibleNames, expandGroup }}>
          <GroupNode
            id="group:ACC-SW-01"
            type="deviceGroup"
            data={data}
            selected={false}
            dragging={false}
            draggable
            selectable
            deletable
            zIndex={0}
            isConnectable
            positionAbsoluteX={0}
            positionAbsoluteY={0}
          />
        </TopologyCanvasContext>
      </ReactFlowProvider>
    </I18nextProvider>,
  );
  return expandGroup;
}

describe('GroupNode', () => {
  it('names the group by its count and says what selecting it does', () => {
    renderGroup(null);
    expect(screen.getByTestId('topology-group-label')).toHaveTextContent('4 clients');
    expect(screen.getByTestId('topology-group-node')).toHaveAccessibleName(
      '4 clients of ACC-SW-01. Select to show them.',
    );
  });

  it('expands itself on select', () => {
    const expand = renderGroup(null);
    fireEvent.click(screen.getByTestId('topology-group-node'));
    expect(expand).toHaveBeenCalledWith('group:ACC-SW-01');
  });

  it('shows its label only where the canvas has room for it', () => {
    renderGroup(new Set());
    expect(screen.getByTestId('topology-group-label')).toHaveAttribute('data-visible', 'false');
  });
});
