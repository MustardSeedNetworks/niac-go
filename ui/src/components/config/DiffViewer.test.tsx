/**
 * DiffViewer.test.tsx
 *
 * Block/Overlay merge-view toggle: default is "Block" (existing
 * side-by-side columns); switching to "Overlay" collapses the two
 * columns into one unified column without losing any diff lines.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import '../../i18n';
import { DiffViewer } from './DiffViewer';

const leftContent = 'a\nb\nc';
const rightContent = 'a\nchanged\nc';

function renderDiffViewer() {
  return render(
    <DiffViewer
      leftContent={leftContent}
      rightContent={rightContent}
      leftLabel="left.yaml"
      rightLabel="right.yaml"
      mergeDecisions={new Map()}
      onMergeDecision={vi.fn()}
    />,
  );
}

describe('DiffViewer — Block/Overlay view mode toggle', () => {
  it('defaults to Block mode with left/right column headers', () => {
    renderDiffViewer();

    expect(screen.getByRole('radio', { name: 'Block' })).toBeChecked();
    expect(screen.getByRole('radio', { name: 'Overlay' })).not.toBeChecked();
    expect(screen.getByText('left.yaml')).toBeInTheDocument();
    expect(screen.getByText('right.yaml')).toBeInTheDocument();
  });

  it('switches to Overlay mode and drops the column headers', async () => {
    const user = userEvent.setup();
    renderDiffViewer();

    await user.click(screen.getByRole('radio', { name: 'Overlay' }));

    expect(screen.getByRole('radio', { name: 'Overlay' })).toBeChecked();
    expect(screen.getByRole('radio', { name: 'Block' })).not.toBeChecked();
    expect(screen.queryByText('left.yaml')).not.toBeInTheDocument();
    expect(screen.queryByText('right.yaml')).not.toBeInTheDocument();

    // Both the removed ("b") and added ("changed") lines still render
    // in the unified column.
    expect(screen.getByText('b')).toBeInTheDocument();
    expect(screen.getByText('changed')).toBeInTheDocument();
  });
});
