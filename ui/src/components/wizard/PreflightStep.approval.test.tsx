import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/errors';
import '../../i18n';
import { PreflightStep } from './PreflightStep';

const approveAttachment = vi.fn();
const preflightSimulation = vi.fn();
const scope = vi.hoisted(() => ({ isAdmin: true }));
vi.mock('../../api/client', () => ({
  approveAttachment: (policy: unknown, password: string) => approveAttachment(policy, password),
  preflightSimulation: (payload: unknown) => preflightSimulation(payload),
  fetchAttachmentPolicies: () => Promise.resolve({ policies: [] }),
  fetchSimulationAttachments: () => Promise.resolve({ routed: false, attachments: [] }),
}));

vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => scope,
}));

const request = { interface: 'en10', scenarioName: 'modern-hospital' };
const password = 'correct horse battery staple 42';
const safeReport = { safe: true, diagnostics: [], topology: { networks: [], binding: {} } };

describe('PreflightStep on an interface no policy approves', () => {
  beforeEach(() => {
    scope.isAdmin = true;
    approveAttachment.mockReset();
    preflightSimulation.mockReset();
  });

  it('asks an administrator once, records a direct approval, then starts', async () => {
    const user = userEvent.setup();
    const onStart = vi.fn();
    approveAttachment.mockResolvedValue({ policies: [{ interface: 'en10', mode: 'direct' }] });
    preflightSimulation.mockResolvedValue(safeReport);

    render(<PreflightStep request={request} onStart={onStart} />);
    await user.click(await screen.findByTestId('wizard-preflight-start'));

    expect(screen.getByTestId('approve-interface-dialog')).toHaveTextContent(
      'Allow NIAC to send simulated traffic on en10? This puts simulated devices on that network.',
    );
    expect(screen.getByTestId('approve-interface-confirm')).toBeDisabled();
    await user.type(screen.getByTestId('step-up-password'), password);
    await user.click(screen.getByTestId('approve-interface-confirm'));

    await waitFor(() => expect(onStart).toHaveBeenCalledTimes(1));
    expect(approveAttachment).toHaveBeenCalledWith({ interface: 'en10', mode: 'direct' }, password);
    expect(onStart).toHaveBeenCalledWith(
      expect.objectContaining({ interface: 'en10', attachmentMode: 'direct' }),
    );
  });

  it('approves a trunk with the VLANs chosen in the dialog', async () => {
    const user = userEvent.setup();
    approveAttachment.mockResolvedValue({
      policies: [{ interface: 'en10', mode: 'trunk', allowedVlans: [200, 201] }],
    });
    preflightSimulation.mockResolvedValue(safeReport);

    render(<PreflightStep request={request} onStart={vi.fn()} />);
    await user.click(await screen.findByTestId('wizard-preflight-start'));
    await user.selectOptions(screen.getByTestId('approve-interface-mode'), 'trunk');
    await user.clear(screen.getByTestId('approve-interface-vlans'));
    await user.type(screen.getByTestId('approve-interface-vlans'), '201, 200');
    await user.type(screen.getByTestId('step-up-password'), password);
    await user.click(screen.getByTestId('approve-interface-confirm'));

    await waitFor(() =>
      expect(approveAttachment).toHaveBeenCalledWith(
        { interface: 'en10', mode: 'trunk', allowedVlans: [200, 201] },
        password,
      ),
    );
  });

  it('keeps the dialog open with the daemon refusal inline', async () => {
    const user = userEvent.setup();
    approveAttachment.mockRejectedValue(
      new ApiError('This daemon cannot record the approval.', 403, 'permission_denied', []),
    );

    render(<PreflightStep request={request} onStart={vi.fn()} />);
    await user.click(await screen.findByTestId('wizard-preflight-start'));
    await user.type(screen.getByTestId('step-up-password'), password);
    await user.click(screen.getByTestId('approve-interface-confirm'));

    expect(await screen.findByTestId('approve-interface-error')).toHaveTextContent(
      'This daemon cannot record the approval.',
    );
    expect(screen.getByTestId('approve-interface-dialog')).toBeInTheDocument();
    expect(preflightSimulation).not.toHaveBeenCalled();
  });

  it('keeps the dialog open with a wrong password on the field', async () => {
    const user = userEvent.setup();
    approveAttachment.mockRejectedValue(
      new ApiError(
        'That password is not correct.',
        403,
        'permission_denied',
        [],
        undefined,
        'Re-enter your NIAC password.',
        'password',
      ),
    );

    render(<PreflightStep request={request} onStart={vi.fn()} />);
    await user.click(await screen.findByTestId('wizard-preflight-start'));
    await user.type(screen.getByTestId('step-up-password'), password);
    await user.click(screen.getByTestId('approve-interface-confirm'));

    await waitFor(() =>
      expect(screen.getByTestId('step-up-password')).toHaveAccessibleDescription(
        /That password is not correct\./,
      ),
    );
    expect(screen.queryByTestId('approve-interface-error')).toBeNull();
    expect(screen.getByTestId('approve-interface-dialog')).toBeInTheDocument();
    expect(preflightSimulation).not.toHaveBeenCalled();
  });

  it('confirms with Enter and never keeps the password for another attempt', async () => {
    const user = userEvent.setup();
    approveAttachment.mockRejectedValue(
      new ApiError('That password is not correct.', 403, 'permission_denied', []),
    );

    render(<PreflightStep request={request} onStart={vi.fn()} />);
    await user.click(await screen.findByTestId('wizard-preflight-start'));
    await user.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);

    await waitFor(() =>
      expect(approveAttachment).toHaveBeenCalledWith(
        { interface: 'en10', mode: 'direct' },
        password,
      ),
    );
    expect(await screen.findByTestId('approve-interface-error')).toBeInTheDocument();
    expect(screen.getByTestId('step-up-password')).toHaveValue('');
    expect(screen.getByTestId('approve-interface-confirm')).toBeDisabled();

    await user.type(screen.getByTestId('step-up-password'), 'half typed');
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    await user.click(screen.getByTestId('wizard-preflight-start'));
    expect(screen.getByTestId('step-up-password')).toHaveValue('');
  });

  it('tells an operator it needs an administrator and offers no start', async () => {
    scope.isAdmin = false;

    render(<PreflightStep request={request} onStart={vi.fn()} />);

    expect(await screen.findByTestId('interface-needs-approval')).toHaveTextContent(
      'en10 needs administrator approval',
    );
    expect(screen.getByTestId('wizard-preflight-start')).toBeDisabled();
  });
});
