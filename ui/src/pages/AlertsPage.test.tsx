/**
 * AlertsPage.test.tsx
 *
 * Covers the two things U4 names on this page: the alert-load failure is
 * reported through a translated string rather than an English literal glued
 * to `error.message`, and the two alert inputs are reachable by their visible
 * labels rather than only by placeholder.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import i18n from '../i18n';
import { renderWithResources as render } from '../test/renderWithResources';
import { AlertsPage } from './AlertsPage';

const fetchAlerts = vi.fn();
const fetchStats = vi.fn();
const updateAlerts = vi.fn();

vi.mock('../api/client', () => ({
  fetchAlerts: () => fetchAlerts(),
  fetchStats: (sessionId: string) => fetchStats(sessionId),
  updateAlerts: (...args: unknown[]) => updateAlerts(...args),
}));

// This isolated page fixture represents an authenticated operator.
vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

vi.mock('../contexts/AppContext', () => ({
  useAppState: () => ({ data: null, error: null, loading: false, refetch: vi.fn() }),
}));

describe('AlertsPage', () => {
  beforeEach(async () => {
    fetchAlerts.mockReset();
    fetchStats.mockReset();
    updateAlerts.mockReset();
    await i18n.changeLanguage('en');
  });

  it('labels the threshold and webhook inputs', async () => {
    fetchAlerts.mockResolvedValue({
      packetsThreshold: 100,
      webhookUrl: 'https://x.test/h',
      revision: 'r1',
    });
    render(<AlertsPage />);

    // The inputs render as soon as the fetch resolves; their values are
    // mirrored in from `data` by an effect one tick later.
    await waitFor(() => {
      expect(screen.getByLabelText('Packet threshold')).toHaveValue(100);
    });
    expect(screen.getByLabelText('Webhook URL')).toHaveValue('https://x.test/h');
  });

  it('reports a load failure through a translated string', async () => {
    fetchAlerts.mockRejectedValue(new Error('daemon unreachable'));
    await i18n.changeLanguage('es');
    render(<AlertsPage />);

    await waitFor(() => {
      expect(screen.getByText(/daemon unreachable/)).toBeInTheDocument();
    });
    // The surrounding sentence has to travel with the language; only the
    // daemon's own message stays verbatim.
    expect(screen.queryByText(/Unable to load alerts/)).not.toBeInTheDocument();
  });

  it('localizes the actions, the field help and the intro link (niac-go#2403)', async () => {
    fetchAlerts.mockResolvedValue({ packetsThreshold: 100, webhookUrl: '', revision: 'r1' });
    await i18n.changeLanguage('es');
    render(<AlertsPage />);

    expect(await screen.findByRole('button', { name: 'Guardar alertas' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Restablecer' })).toBeInTheDocument();
    // Trans fills the link from the locale string; the target must survive.
    expect(screen.getByRole('link', { name: 'SECURITY.md' })).toHaveAttribute(
      'href',
      expect.stringContaining('SECURITY.md'),
    );
    expect(screen.getByText('--webhook-allowed-host').tagName).toBe('CODE');
    expect(screen.queryByText(/Save alerts|Reset/)).not.toBeInTheDocument();
  });

  it('keeps what is typed while a save is on its way', async () => {
    const opened = { packetsThreshold: 100, webhookUrl: '', revision: 'opened' };
    const kept = { packetsThreshold: 200, webhookUrl: '', revision: 'kept' };
    fetchAlerts.mockResolvedValue(opened);
    let answer: (policy: typeof kept) => void = () => undefined;
    updateAlerts.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const user = userEvent.setup();
    render(<AlertsPage />);
    const threshold = await screen.findByTestId('alert-packet-threshold');
    await waitFor(() => expect(threshold).toHaveValue(100));
    await user.clear(threshold);
    await user.type(threshold, '200');
    await user.click(screen.getByTestId('alert-save'));
    await user.type(threshold, '0');

    fetchAlerts.mockResolvedValue(kept);
    await act(async () => answer(kept));

    expect(await screen.findByTestId('alert-saved')).toBeInTheDocument();
    expect(threshold).toHaveValue(2000);
    expect(screen.getByTestId('alert-save')).toBeEnabled();
    updateAlerts.mockResolvedValue({ ...kept, packetsThreshold: 2000 });
    await user.click(screen.getByTestId('alert-save'));
    expect(updateAlerts).toHaveBeenLastCalledWith(
      expect.objectContaining({ packetsThreshold: 2000 }),
      'kept',
    );
  });

  it('keeps the saved values when they cannot be read back', async () => {
    fetchAlerts.mockResolvedValue({ packetsThreshold: 100, webhookUrl: '', revision: 'opened' });
    updateAlerts.mockResolvedValue({ packetsThreshold: 200, webhookUrl: '', revision: 'kept' });
    const user = userEvent.setup();
    render(<AlertsPage />);
    const threshold = await screen.findByTestId('alert-packet-threshold');
    await waitFor(() => expect(threshold).toHaveValue(100));
    await user.clear(threshold);
    await user.type(threshold, '200');
    const reads = fetchAlerts.mock.calls.length;
    fetchAlerts.mockRejectedValue(new Error('daemon unreachable'));

    await user.click(screen.getByTestId('alert-save'));

    expect(await screen.findByTestId('alert-saved')).toBeInTheDocument();
    expect(fetchAlerts.mock.calls.length).toBeGreaterThan(reads);
    expect(threshold).toHaveValue(200);
    await user.type(threshold, '0');
    await user.click(screen.getByTestId('alert-save'));
    expect(updateAlerts).toHaveBeenLastCalledWith(
      expect.objectContaining({ packetsThreshold: 2000 }),
      'kept',
    );
  });

  it('saves against the version it was filled from, not one fetched while typing', async () => {
    const opened = { packetsThreshold: 100, webhookUrl: '', revision: 'opened' };
    const theirs = { packetsThreshold: 900, webhookUrl: '', revision: 'theirs' };
    fetchAlerts.mockResolvedValue(opened);
    updateAlerts.mockRejectedValue(new ApiError('Someone else changed it', 409, 'conflict'));
    const client = new QueryClient();
    const user = userEvent.setup();
    render(
      <QueryClientProvider client={client}>
        <AlertsPage />
      </QueryClientProvider>,
    );
    const threshold = await screen.findByTestId('alert-packet-threshold');
    await waitFor(() => expect(threshold).toHaveValue(100));
    await user.clear(threshold);
    await user.type(threshold, '200');

    fetchAlerts.mockResolvedValue(theirs);
    await act(() => client.refetchQueries());
    await user.click(screen.getByTestId('alert-save'));

    await waitFor(() =>
      expect(updateAlerts).toHaveBeenCalledWith(
        { packetsThreshold: 200, webhookUrl: '' },
        'opened',
      ),
    );
    // The typed value stays until the operator resets to the saved policy.
    expect(threshold).toHaveValue(200);
    await user.click(screen.getByRole('button', { name: 'Reset' }));
    expect(threshold).toHaveValue(900);
  });
});
