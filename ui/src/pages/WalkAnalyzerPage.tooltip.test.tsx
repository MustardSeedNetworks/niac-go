/**
 * WalkAnalyzerPage.tooltip.test.tsx — the page's controls explain themselves
 * to the keyboard as well as the pointer, and a token that may not write gets
 * the reason instead of an action.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { LibraryFileEntry } from '../api/library-client';
import { ScopeProvider } from '../contexts/ScopeContext';
import '../i18n';
import { isTooltipShown, tooltipOf } from '../test/tooltipDom';
import { WalkAnalyzerPage } from './WalkAnalyzerPage';

const analyzeWalk = vi.fn();
const scope = vi.hoisted(() => ({ value: 'admin' }));

vi.mock('../api/client', () => ({
  analyzeWalk: (filename: string) => analyzeWalk(filename),
}));
vi.mock('../api/library-client', () => ({
  fetchLibraryWalks: () =>
    Promise.resolve([
      {
        name: 'router.walk',
        sizeBytes: 200,
        modifiedAt: '2026-09-15T00:00:00Z',
        source: 'starter',
        edited: false,
      } satisfies LibraryFileEntry,
    ]),
}));
vi.mock('../api/requestCore', () => ({
  deduplicatedGet: vi.fn(async () => ({ scope: scope.value })),
}));

function renderPage() {
  return render(
    <ScopeProvider>
      <WalkAnalyzerPage />
    </ScopeProvider>,
  );
}

// The page and its walk-profile creator render slowly on a loaded runner.
vi.setConfig({ testTimeout: 20_000 });

beforeEach(() => {
  analyzeWalk.mockReset();
  scope.value = 'admin';
});

describe('walk analyzer tooltips', () => {
  it('keeps the label as the path input name and shows its instructions by hover and by keyboard', async () => {
    const user = userEvent.setup();
    renderPage();
    const path = await screen.findByTestId('walk-analyzer-path-input');
    const label = document.querySelector(`label[for="${path.id}"]`)?.textContent?.trim();
    expect(label).toBeTruthy();
    const bubble = tooltipOf(path);

    fireEvent.mouseOver(path);
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    // Hoverable: moving onto the bubble does not close it.
    fireEvent.mouseOut(path, { relatedTarget: bubble });
    fireEvent.mouseOver(bubble);
    expect(isTooltipShown(bubble)).toBe(true);

    fireEvent.mouseOut(bubble);
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(false));

    // Leave and come back by keyboard: focus alone opens it again.
    act(() => path.focus());
    act(() => path.blur());
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(false));
    act(() => path.focus());
    expect(path).toHaveFocus();
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    expect(path).toHaveAccessibleDescription(/.+/);
    expect(path).toHaveAccessibleName(label);

    await user.keyboard('{Escape}');
    expect(isTooltipShown(bubble)).toBe(false);
    expect(path).toHaveFocus();
  });

  it('explains the Analyze button by keyboard focus', async () => {
    const user = userEvent.setup();
    renderPage();
    const button = await screen.findByTestId('walk-analyzer-analyze-button');
    await waitFor(() => expect(button).not.toHaveAttribute('aria-disabled', 'true'));
    const bubble = tooltipOf(button);

    act(() => button.focus());
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    expect(button).toHaveAccessibleDescription(/.+/);

    await user.keyboard('{Escape}');
    expect(isTooltipShown(bubble)).toBe(false);
    expect(button).toHaveFocus();
  });
});

describe('walk analyzer with a read-only token', () => {
  it('reveals the reason without running the analysis by mouse, Enter, or Space', async () => {
    scope.value = 'read-only';
    const user = userEvent.setup();
    renderPage();
    const button = await screen.findByTestId('walk-analyzer-analyze-button');
    await waitFor(() => expect(button).toHaveAttribute('aria-disabled', 'true'));
    const bubble = tooltipOf(button);

    fireEvent.mouseOver(button);
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    expect(bubble).toHaveTextContent('Your token does not allow this action.');
    expect(button).toHaveAccessibleDescription('Your token does not allow this action.');

    act(() => button.focus());
    await user.keyboard('{Enter}');
    await user.keyboard(' ');
    await user.click(button);
    expect(analyzeWalk).not.toHaveBeenCalled();
    expect(button).toHaveAttribute('aria-disabled', 'true');
  });
});
