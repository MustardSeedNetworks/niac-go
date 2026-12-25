import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import '../i18n';
import { HealthSettings } from './HealthSettings';
import { LibraryBackupSettings } from './LibraryBackupSettings';

const api = vi.hoisted(() => ({
  fetchReadiness: vi.fn(),
  downloadSupportBundle: vi.fn(),
  downloadLibraryBackup: vi.fn(),
  restoreLibrary: vi.fn(),
  saveFile: vi.fn(),
}));
const scope = vi.hoisted(() => ({ isAdmin: true, loading: false, error: null as string | null }));
vi.mock('../api/maintenance', async (original) => ({
  ...(await original<typeof import('../api/maintenance')>()),
  ...api,
}));
vi.mock('../contexts/ScopeContext', () => ({ useScope: () => scope }));

const password = 'correct horse battery staple 42';
const archive = new File(['archive'], 'niac-library.tar.gz', { type: 'application/gzip' });
const refusal = (message: string, field?: string) =>
  new ApiError(message, 400, 'invalid_input', [], undefined, 'Try another.', field);

beforeEach(() => {
  for (const mock of Object.values(api)) mock.mockReset();
  scope.isAdmin = true;
  scope.loading = false;
  scope.error = null;
  api.fetchReadiness.mockResolvedValue({
    status: 'not_ready',
    checks: { config: { status: 'error' }, library: { status: 'ok' } },
  });
});

describe('HealthSettings', () => {
  it('shows an idle daemon as idle, not failed', async () => {
    render(<HealthSettings />);
    expect(await screen.findByTestId('health-config')).toHaveTextContent('Idle');
    expect(screen.getByTestId('health-library')).toHaveTextContent('OK');
  });

  it('downloads the support bundle, or says why it could not', async () => {
    const bundle = new Blob(['bundle']);
    api.downloadSupportBundle.mockResolvedValueOnce(bundle);
    render(<HealthSettings />);
    await userEvent.click(screen.getByTestId('support-bundle-download'));
    expect(api.saveFile).toHaveBeenCalledWith(bundle, 'niac-support');

    api.downloadSupportBundle.mockRejectedValueOnce(refusal('It could not be collected.'));
    await userEvent.click(screen.getByTestId('support-bundle-download'));
    expect(await screen.findByTestId('health-error')).toHaveTextContent(
      'It could not be collected.',
    );
  });
});

describe('HealthSettings for another role', () => {
  it('says who may download the support bundle', async () => {
    scope.isAdmin = false;
    render(<HealthSettings />);
    expect(await screen.findByTestId('health-library')).toBeInTheDocument();
    expect(screen.getByTestId('support-bundle-admin-only')).toHaveTextContent(
      'Only an administrator can download the support bundle.',
    );
    expect(screen.queryByTestId('support-bundle-download')).toBeNull();
  });

  it('says nothing about roles while the role loads', async () => {
    scope.isAdmin = false;
    scope.loading = true;
    render(<HealthSettings />);
    expect(await screen.findByTestId('health-library')).toBeInTheDocument();
    expect(screen.queryByTestId('support-bundle-admin-only')).toBeNull();
  });

  it('shows the error, not a rule, when the role could not be read', async () => {
    scope.isAdmin = false;
    scope.error = 'The daemon did not answer.';
    render(<HealthSettings />);
    expect(await screen.findByTestId('support-bundle-admin-only')).toHaveTextContent(
      'The daemon did not answer.',
    );
  });
});

describe('LibraryBackupSettings', () => {
  const openRestore = async () => {
    render(<LibraryBackupSettings />);
    await userEvent.click(screen.getByTestId('library-restore-open'));
    await userEvent.upload(screen.getByTestId('library-restore-file'), archive);
  };

  it('is offered to administrators only', () => {
    scope.isAdmin = false;
    render(<LibraryBackupSettings />);
    expect(screen.getByTestId('library-backup-admin-only')).toBeInTheDocument();
    expect(screen.queryByTestId('library-backup-download')).toBeNull();
  });

  it('downloads a backup, or says why it could not', async () => {
    const backup = new Blob(['backup']);
    api.downloadLibraryBackup.mockResolvedValueOnce(backup);
    render(<LibraryBackupSettings />);
    await userEvent.click(screen.getByTestId('library-backup-download'));
    expect(api.saveFile).toHaveBeenCalledWith(backup, 'niac-library');

    api.downloadLibraryBackup.mockRejectedValueOnce(refusal('It could not be backed up.'));
    await userEvent.click(screen.getByTestId('library-backup-download'));
    expect(await screen.findByTestId('library-backup-error')).toHaveTextContent(
      'It could not be backed up.',
    );
  });

  it('says that an empty library has nothing to back up', async () => {
    api.downloadLibraryBackup.mockRejectedValueOnce(
      new ApiError('from the server', 412, 'precondition'),
    );
    render(<LibraryBackupSettings />);
    await userEvent.click(screen.getByTestId('library-backup-download'));
    expect(await screen.findByTestId('library-backup-error')).toHaveTextContent(
      'There is nothing to back up yet.',
    );
    expect(screen.getByTestId('library-backup-error')).toHaveTextContent(
      'library path points to another directory',
    );
  });

  it('restores the chosen file once confirmed with the password', async () => {
    api.restoreLibrary.mockResolvedValue({ status: 'restored' });
    await openRestore();
    expect(screen.getByTestId('library-restore-confirm')).toBeDisabled();
    await userEvent.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);
    await waitFor(() => expect(api.restoreLibrary).toHaveBeenCalledWith(archive, password));
    expect(await screen.findByTestId('library-restore-done')).toHaveTextContent('restored');
    expect(screen.getByTestId('library-restore-reload')).toBeInTheDocument();
    expect(screen.queryByTestId('library-restore-skipped')).toBeNull();
  });

  it('names what the archive held besides a library', async () => {
    api.restoreLibrary.mockResolvedValue({
      status: 'restored',
      skipped: ['notes.txt', 'other'],
      skippedMore: 3,
    });
    await openRestore();
    await userEvent.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);
    const skipped = await screen.findByTestId('library-restore-skipped');
    expect(skipped).toHaveTextContent('Not restored: notes.txt, other and 3 more.');
    expect(skipped).toHaveTextContent('Make a new backup and delete this one.');
  });

  it('shows a refused file on the file field and keeps the dialog open', async () => {
    api.restoreLibrary.mockRejectedValue(refusal('That is not a backup.', 'file'));
    await openRestore();
    await userEvent.type(screen.getByTestId('step-up-password'), password);
    await userEvent.click(screen.getByTestId('library-restore-confirm'));
    await waitFor(() =>
      expect(screen.getByTestId('library-restore-file')).toHaveAccessibleDescription(
        /That is not a backup\. Try another\./,
      ),
    );
    expect(screen.queryByTestId('library-restore-error')).toBeNull();
    expect(screen.getByTestId('step-up-password')).toHaveValue('');
  });
});
