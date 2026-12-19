import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/errors';
import '../../i18n';
import { renderWithToasts } from '@mustardseednetworks/ui-shared/test/renderWithToasts';
import { RunningActions } from './RunningActions';

const fetchConfig = vi.fn();

// An authenticated operator, so Stop is not gated by scope.
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));

vi.mock('../../api/client', () => ({
  fetchConfig: () => fetchConfig(),
}));

describe('RunningActions', () => {
  beforeEach(() => {
    fetchConfig.mockReset();
  });

  it('shows a download failure inline beside the buttons, not as a toast', async () => {
    const user = userEvent.setup();
    fetchConfig.mockRejectedValue(
      new ApiError('No configuration is loaded.', 503, 'unavailable', [], 'REQ-DL'),
    );

    renderWithToasts(
      <MemoryRouter>
        <RunningActions startedAt="2026-12-09T12:00:00Z" stopping={false} onStop={vi.fn()} />
      </MemoryRouter>,
    );

    await user.click(screen.getByRole('button', { name: 'Download YAML' }));

    const shown = await screen.findByTestId('runtime-download-error');
    expect(shown).toHaveTextContent('No configuration is loaded.');
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-DL');
  });

  it('does not show an error after a successful download', async () => {
    const user = userEvent.setup();
    fetchConfig.mockResolvedValue({ content: 'devices: []', filename: 'niac-config.yaml' });

    // jsdom doesn't implement createObjectURL/revokeObjectURL
    URL.createObjectURL = vi.fn(() => 'blob:mock');
    URL.revokeObjectURL = vi.fn();

    renderWithToasts(
      <MemoryRouter>
        <RunningActions startedAt="2026-12-09T12:00:00Z" stopping={false} onStop={vi.fn()} />
      </MemoryRouter>,
    );

    await user.click(screen.getByRole('button', { name: 'Download YAML' }));

    expect(fetchConfig).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('asks to stop with the one red button', async () => {
    const user = userEvent.setup();
    const onStop = vi.fn();
    renderWithToasts(
      <MemoryRouter>
        <RunningActions stopping={false} onStop={onStop} />
      </MemoryRouter>,
    );
    await user.click(screen.getByTestId('runtime-stop'));
    expect(onStop).toHaveBeenCalledTimes(1);
  });
});
