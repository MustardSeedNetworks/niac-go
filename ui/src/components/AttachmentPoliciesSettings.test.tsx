import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import type { ApprovedAttachment } from '../api/fabric-types';
import '../i18n';
import { AttachmentPoliciesSettings } from './AttachmentPoliciesSettings';

const api = vi.hoisted(() => ({
  fetchAttachmentPolicies: vi.fn(),
  fetchInterfaces: vi.fn(),
  approveAttachment: vi.fn(),
  changeAttachment: vi.fn(),
  removeAttachment: vi.fn(),
}));
const scope = vi.hoisted(() => ({ isAdmin: true }));
vi.mock('../api/client', () => api);
vi.mock('../contexts/ScopeContext', () => ({ useScope: () => scope }));

const password = 'correct horse battery staple 42';
const access: ApprovedAttachment = { interface: 'en10', mode: 'access', accessVlan: 200 };
const flag: ApprovedAttachment = { interface: 'en0', mode: 'direct', fromFlag: true };

describe('AttachmentPoliciesSettings', () => {
  beforeEach(() => {
    for (const fn of Object.values(api)) fn.mockReset();
    scope.isAdmin = true;
    api.fetchAttachmentPolicies.mockResolvedValue({ policies: [access, flag] });
  });

  it('lists each approval and offers no change to one from a flag', async () => {
    render(<AttachmentPoliciesSettings />);
    const row = await screen.findByTestId('attachment-policy-en10=access:200');
    expect(row).toHaveTextContent('Access, VLAN 200');
    expect(within(row).getByTestId('attachment-policy-change-en10=access:200')).toBeVisible();
    const flagRow = screen.getByTestId('attachment-policy-en0=direct');
    expect(flagRow).toHaveTextContent("Set on the daemon's command line");
    expect(within(flagRow).queryByRole('button')).toBeNull();
  });

  it('removes an approval with the password and shows the set that remains', async () => {
    const user = userEvent.setup();
    api.removeAttachment.mockResolvedValue({ policies: [flag], replaced: [] });
    render(<AttachmentPoliciesSettings />);
    await user.click(await screen.findByTestId('attachment-policy-remove-en10=access:200'));
    expect(screen.getByTestId('remove-approval-dialog')).toHaveTextContent(
      'NIAC will no longer start scenarios on en10 as en10=access:200.',
    );
    expect(screen.getByTestId('remove-approval-confirm')).toBeDisabled();
    await user.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);

    await waitFor(() => expect(api.removeAttachment).toHaveBeenCalledWith(access, password));
    await waitFor(() =>
      expect(screen.queryByTestId('attachment-policy-en10=access:200')).toBeNull(),
    );
    expect(screen.queryByTestId('remove-approval-dialog')).toBeNull();
  });

  it('changes an approval to exactly what was picked', async () => {
    const user = userEvent.setup();
    const trunk: ApprovedAttachment = {
      interface: 'en10',
      mode: 'trunk',
      allowedVlans: [200, 300],
    };
    api.changeAttachment.mockResolvedValue({
      policies: [trunk, flag],
      replaced: ['en10=access:200'],
    });
    render(<AttachmentPoliciesSettings />);
    await user.click(await screen.findByTestId('attachment-policy-change-en10=access:200'));
    expect(screen.getByTestId('approve-interface-replaces')).toHaveTextContent(
      'en10 is approved now as en10=access:200.',
    );
    await user.selectOptions(screen.getByTestId('approve-interface-mode'), 'trunk');
    await user.clear(screen.getByTestId('approve-interface-vlans'));
    await user.type(screen.getByTestId('approve-interface-vlans'), '300, 200');
    await user.type(screen.getByTestId('step-up-password'), password);
    await user.click(screen.getByTestId('approve-interface-confirm'));

    await waitFor(() =>
      expect(api.changeAttachment).toHaveBeenCalledWith(
        { from: access, to: { interface: 'en10', mode: 'trunk', allowedVlans: [200, 300] } },
        password,
      ),
    );
    expect(await screen.findByTestId('attachment-policy-en10=trunk:200,300')).toHaveTextContent(
      'Trunk, VLANs 200, 300',
    );
  });

  it('approves another interface picked from the host list', async () => {
    const user = userEvent.setup();
    api.fetchInterfaces.mockResolvedValue({
      interfaces: [
        { name: 'en10', present: true },
        { name: 'gone0', present: false },
        { name: 'eth1', present: true },
      ],
    });
    api.approveAttachment.mockResolvedValue({
      policies: [access, flag, { interface: 'eth1', mode: 'direct' }],
      replaced: [],
    });
    render(<AttachmentPoliciesSettings />);
    await screen.findByTestId('attachment-policy-en10=access:200');
    await user.click(screen.getByTestId('attachment-policy-approve'));
    const choices = screen.getByTestId('approve-interface-name');
    expect(within(choices).queryByText('gone0')).toBeNull();
    await user.selectOptions(choices, 'eth1');
    await user.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);

    await waitFor(() =>
      expect(api.approveAttachment).toHaveBeenCalledWith(
        { interface: 'eth1', mode: 'direct' },
        password,
      ),
    );
    expect(await screen.findByTestId('attachment-policy-eth1=direct')).toBeVisible();
  });

  it('keeps the dialog open with a wrong password on the field and the field cleared', async () => {
    const user = userEvent.setup();
    api.removeAttachment.mockRejectedValue(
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
    render(<AttachmentPoliciesSettings />);
    await user.click(await screen.findByTestId('attachment-policy-remove-en10=access:200'));
    await user.type(screen.getByTestId('step-up-password'), password);
    await user.click(screen.getByTestId('remove-approval-confirm'));

    await waitFor(() => expect(screen.getByTestId('step-up-password')).toHaveValue(''));
    expect(screen.getByTestId('step-up-password')).toHaveAccessibleDescription(
      /That password is not correct\./,
    );
    expect(screen.queryByTestId('remove-approval-error')).toBeNull();
    expect(screen.getByTestId('attachment-policy-en10=access:200')).toBeVisible();
  });

  it('shows anyone but an administrator the list without actions', async () => {
    scope.isAdmin = false;
    render(<AttachmentPoliciesSettings />);
    await screen.findByTestId('attachment-policy-en10=access:200');
    expect(screen.queryByRole('button')).toBeNull();
    expect(screen.getByTestId('attachment-policies-admin-only')).toBeVisible();
  });

  it('says so when nothing is approved', async () => {
    api.fetchAttachmentPolicies.mockResolvedValue({ policies: [] });
    render(<AttachmentPoliciesSettings />);
    expect(await screen.findByTestId('attachment-policies-empty')).toHaveTextContent(
      'No interface is approved yet.',
    );
  });
});
