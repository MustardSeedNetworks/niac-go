import { act, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { ActionFailure } from './ActionFailure';

const error = {
  message: 'Interface feth0 does not exist on this host.',
  hint: 'Run `niac interfaces` to list them.',
  requestId: 'REQ-9',
  code: 'interface_not_found',
  details: [{ field: 'interface', reason: 'does not exist' }],
};

describe('ActionFailure', () => {
  it('renders nothing without an error', () => {
    render(<ActionFailure error={null} data-testid="x" />);
    expect(screen.queryByTestId('x')).not.toBeInTheDocument();
  });

  it('shows the message, findings, next step and request ID in English', () => {
    render(<ActionFailure error={error} data-testid="start-error" />);
    const shown = screen.getByTestId('start-error');

    expect(shown).toHaveAttribute('role', 'alert');
    expect(shown).toHaveTextContent('Interface feth0 does not exist on this host.');
    expect(within(shown).getByTestId('action-error-details')).toHaveTextContent(
      'interface does not exist',
    );
    expect(within(shown).getByTestId('action-error-hint')).toHaveTextContent('What to do');
    expect(within(shown).getByText('niac interfaces').tagName).toBe('CODE');
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-9');
    expect(within(shown).getByText('Request ID')).toBeVisible();
  });

  it('says a refusal it knows again when the language changes', async () => {
    const stopped = {
      code: 'precondition',
      message: 'No simulation is running.',
      text: { code: 'no_simulation' },
    };
    render(<ActionFailure error={stopped} data-testid="stopped" />);
    expect(screen.getByTestId('stopped')).toHaveTextContent('No simulation is running.');
    await act(() => i18n.changeLanguage('es'));
    expect(screen.getByTestId('stopped')).toHaveTextContent(
      'No hay ninguna simulación en ejecución.',
    );
    await act(() => i18n.changeLanguage('en'));
  });

  it('copies the request ID and says so', async () => {
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue();
    render(<ActionFailure error={error} />);

    await user.click(screen.getByTestId('action-error-copy'));

    expect(writeText).toHaveBeenCalledWith('REQ-9');
    expect(await screen.findByRole('button', { name: 'Copied' })).toBeVisible();
  });

  it('offers Retry only when the action can be repeated', async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    const { rerender } = render(<ActionFailure error={error} />);
    expect(screen.queryByTestId('action-error-retry')).not.toBeInTheDocument();

    rerender(<ActionFailure error={error} onRetry={onRetry} />);
    await user.click(screen.getByTestId('action-error-retry'));

    expect(onRetry).toHaveBeenCalledOnce();
  });
});
