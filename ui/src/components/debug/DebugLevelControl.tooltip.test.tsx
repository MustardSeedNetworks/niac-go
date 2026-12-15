/**
 * DebugLevelControl.tooltip.test.tsx — each level's description belongs to its
 * own radio, and a token that may not write gets the reason instead of a change.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ScopeProvider } from '../../contexts/ScopeContext';
import { isTooltipShown, tooltipOf } from '../../test/tooltipDom';
import { DebugLevelControl } from './DebugLevelControl';

const updateDebugLevel = vi.fn();
const scope = vi.hoisted(() => ({ value: 'admin' }));

vi.mock('../../api/client', () => ({
  fetchDebugLevel: () => Promise.resolve({ level: 'info', defaultLevel: 'basic' }),
  updateDebugLevel: (payload: unknown) => updateDebugLevel(payload),
}));
vi.mock('../../hooks/useSimulationStatus', () => ({
  useSimulationStatus: () => ({ data: { running: true } }),
}));
vi.mock('../../api/requestCore', () => ({
  deduplicatedGet: vi.fn(async () => ({ scope: scope.value })),
}));

async function renderControl() {
  render(
    <ScopeProvider>
      <DebugLevelControl />
    </ScopeProvider>,
  );
  const info = await screen.findByTestId('debug-level-info');
  await waitFor(() => expect(info).toBeChecked());
  return info;
}

beforeEach(() => {
  updateDebugLevel.mockReset();
  scope.value = 'admin';
});

describe('debug level radios', () => {
  it('describe the focused radio, not a neighbor', async () => {
    const info = await renderControl();
    const trace = screen.getByTestId('debug-level-trace');
    const bubble = tooltipOf(info);
    expect(bubble).not.toBe(tooltipOf(trace));

    act(() => info.focus());
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    expect(isTooltipShown(tooltipOf(trace))).toBe(false);
    expect(info).toHaveAccessibleDescription(bubble.textContent ?? '');
    expect(info).toHaveAccessibleName('Info');

    // Hovering the radio's label opens the same bubble, and it can be hovered in turn.
    act(() => info.blur());
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(false));
    fireEvent.mouseOver(info.parentElement as HTMLElement);
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    fireEvent.mouseOver(bubble);
    expect(isTooltipShown(bubble)).toBe(true);
  });

  it('give a read-only token the reason and do not change the level by mouse or arrow key', async () => {
    scope.value = 'read-only';
    const user = userEvent.setup();
    const info = await renderControl();
    await waitFor(() => expect(info).toHaveAttribute('aria-disabled', 'true'));
    const bubble = tooltipOf(info);

    fireEvent.mouseOver(info.parentElement as HTMLElement);
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    expect(bubble).toHaveTextContent('Your token does not allow this action.');
    expect(info).toHaveAccessibleDescription('Your token does not allow this action.');

    act(() => info.focus());
    await user.keyboard('{ArrowRight}');
    fireEvent.click(screen.getByTestId('debug-level-trace'));
    expect(info).toBeChecked();
    expect(updateDebugLevel).not.toHaveBeenCalled();
  });
});
