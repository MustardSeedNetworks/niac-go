import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import '../i18n';
import { RestartNiac } from './RestartNiac';

const restartNiac = vi.fn();
const scope = vi.hoisted(() => ({ isAdmin: true }));
vi.mock('../api/restart', () => ({
  restartNiac: (password: string) => restartNiac(password),
}));
vi.mock('../contexts/ScopeContext', () => ({ useScope: () => scope }));

const password = 'correct horse battery staple 42';

describe('RestartNiac', () => {
  beforeEach(() => {
    restartNiac.mockReset();
    scope.isAdmin = true;
  });

  it('says restarting signs everyone out and confirms with the password', async () => {
    const user = userEvent.setup();
    restartNiac.mockResolvedValue(undefined);
    render(<RestartNiac />);

    await user.click(screen.getByTestId('restart-niac-open'));
    expect(screen.getByTestId('restart-niac-warning')).toHaveTextContent(
      'Restarting signs everyone out, including you.',
    );
    expect(screen.getByTestId('restart-niac-confirm')).toBeDisabled();
    await user.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);
    await waitFor(() => expect(restartNiac).toHaveBeenCalledWith(password));
  });

  it('keeps the dialog open with a wrong password on the field and the field cleared', async () => {
    const user = userEvent.setup();
    restartNiac.mockRejectedValue(
      new ApiError(
        'That password is not correct.',
        403,
        'permission_denied',
        [],
        undefined,
        'Re-enter it.',
        'password',
      ),
    );
    render(<RestartNiac />);
    await user.click(screen.getByTestId('restart-niac-open'));
    await user.type(screen.getByTestId('step-up-password'), password);
    await user.click(screen.getByTestId('restart-niac-confirm'));

    await waitFor(() => expect(screen.getByTestId('step-up-password')).toHaveValue(''));
    expect(screen.getByTestId('step-up-password')).toHaveAccessibleDescription(
      /That password is not correct\./,
    );
    expect(screen.queryByTestId('restart-niac-error')).toBeNull();
  });

  it('offers no restart to anyone but an administrator', () => {
    scope.isAdmin = false;
    render(<RestartNiac />);
    expect(screen.queryByTestId('restart-niac-open')).toBeNull();
    expect(screen.getByTestId('restart-niac-admin-only')).toBeVisible();
  });
});
