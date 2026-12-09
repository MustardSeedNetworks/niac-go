import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import '../i18n';
import { TrustCertificate } from './TrustCertificate';

const downloadCertificate = vi.fn();
vi.mock('../api/client', () => ({
  downloadCertificate: (format: string) => downloadCertificate(format),
}));

describe('TrustCertificate', () => {
  beforeEach(() => {
    downloadCertificate.mockReset();
    URL.createObjectURL = vi.fn(() => 'blob:cert');
    URL.revokeObjectURL = vi.fn();
  });

  it('says what it does and downloads the chosen form', async () => {
    const user = userEvent.setup();
    downloadCertificate.mockResolvedValue(new Blob(['cert']));
    render(<TrustCertificate />);

    expect(screen.getByTestId('trust-certificate')).toHaveTextContent(
      'so the browser stops warning that the connection is not private',
    );
    await user.click(screen.getByTestId('trust-certificate-macos'));
    await waitFor(() => expect(downloadCertificate).toHaveBeenCalledWith('macos'));
    await user.click(screen.getByTestId('trust-certificate-crt'));
    await waitFor(() => expect(downloadCertificate).toHaveBeenCalledWith('crt'));
    expect(URL.createObjectURL).toHaveBeenCalledTimes(2);
  });

  it('shows a refusal inline with its next step', async () => {
    const user = userEvent.setup();
    downloadCertificate.mockRejectedValue(
      new ApiError(
        'This NIAC serves a certificate it did not generate.',
        422,
        'precondition',
        [],
        undefined,
        'Trust the authority that issued that certificate instead.',
      ),
    );
    render(<TrustCertificate />);
    await user.click(screen.getByTestId('trust-certificate-crt'));

    const failure = await screen.findByTestId('trust-certificate-error');
    expect(failure).toHaveTextContent('did not generate');
    expect(failure).toHaveTextContent('Trust the authority');
  });
});
