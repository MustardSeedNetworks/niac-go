/**
 * niac's parts of the toast system: the translated labels and showError. The
 * queue itself is tested in ui-shared.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { ApiError } from '../api/errors';
import { useToast } from '../hooks/useToast';
import { ToastProvider } from './Toast';

function Probe() {
  const { showError } = useToast();
  return (
    <>
      <button type="button" onClick={() => showError(new Error('daemon unreachable'))}>
        fail
      </button>
      <button
        type="button"
        onClick={() =>
          showError(
            new ApiError('invalid config', 400, 'config_invalid', [
              { field: 'line 65', reason: 'field enabled not found' },
              { reason: 'no devices defined' },
            ]),
            'Import failed',
          )
        }
      >
        fail-api
      </button>
    </>
  );
}

function renderProbe() {
  return render(
    <ToastProvider>
      <Probe />
    </ToastProvider>,
  );
}

describe('toast system', () => {
  it('names the region and the dismiss button in the operator language', async () => {
    const user = userEvent.setup();
    renderProbe();

    expect(screen.getByRole('region', { name: 'Notifications' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'fail' }));
    await user.click(screen.getByRole('button', { name: 'Dismiss notification' }));
    expect(screen.queryByTestId('toast')).not.toBeInTheDocument();
  });

  it('showError reports the failure under the default title', async () => {
    const user = userEvent.setup();
    renderProbe();

    await user.click(screen.getByRole('button', { name: 'fail' }));

    const toast = screen.getByRole('alert');
    expect(toast).toHaveTextContent('Request failed');
    expect(toast).toHaveTextContent('daemon unreachable');
  });

  it('showError lists the server details and honours a custom title', async () => {
    const user = userEvent.setup();
    renderProbe();

    await user.click(screen.getByRole('button', { name: 'fail-api' }));

    const toast = screen.getByRole('alert');
    expect(toast).toHaveTextContent('Import failed');
    expect(toast).toHaveTextContent('line 65: field enabled not found');
    expect(toast).toHaveTextContent('no devices defined');
  });
});
