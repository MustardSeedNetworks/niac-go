/**
 * RunHistoryCard.duration.test.tsx — a run's duration reads as minutes and
 * seconds, never as the raw millisecond count the daemon records.
 */
import { screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { useApiResource } from '../../hooks/useApiResource';
import { renderWithResources as render } from '../../test/renderWithResources';
import '../../i18n';
import { RunHistoryCard } from './RunHistoryCard';

const fetchHistory = vi.fn(() =>
  Promise.resolve([
    {
      id: 1,
      startedAt: '2026-09-10T07:37:13Z',
      durationMs: 762887,
      interface: 'feth0',
      configName: 'clinic.yaml',
      deviceCount: 2,
      packetsSent: 0,
      packetsReceived: 0,
      errors: 0,
    },
  ]),
);

vi.mock('../../api/client', () => ({
  fetchHistory: () => fetchHistory(),
  fetchHistoryPage: () => fetchHistory(),
}));

vi.mock('../../contexts/AppContext', () => ({
  useAppState: () => useApiResource(() => fetchHistory(), ['history', null]),
}));

describe('RunHistoryCard duration', () => {
  it('reads as minutes and seconds, not a raw count', async () => {
    render(
      <MemoryRouter initialEntries={['/runtime#recent-runs']}>
        <RunHistoryCard />
      </MemoryRouter>,
    );
    const row = await screen.findByTestId('history-run');
    expect(row).toHaveTextContent('12 min 42 sec');
    expect(row).not.toHaveTextContent('762887');
  });
});
