// This isolated component fixture represents an authenticated operator.
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import '../../i18n';
import { renderWithToasts } from '@mustardseednetworks/ui-shared/test/renderWithToasts';
import { ApiError } from '../../api/errors';
import { installContentBundleWithProgress } from '../../api/library-client';
import { ContentBundleUploader } from './ContentBundleUploader';

vi.mock('../../api/library-client', () => ({
  installContentBundleWithProgress: vi.fn(),
}));

function makeFile(name: string, size: number): File {
  return new File([new Uint8Array(Math.max(size, 0))], name, { type: 'application/gzip' });
}

describe('ContentBundleUploader', () => {
  beforeEach(() => {
    vi.mocked(installContentBundleWithProgress).mockReset();
  });

  it('rejects a file with the wrong extension', () => {
    renderWithToasts(<ContentBundleUploader />);
    const input = screen.getByTestId('content-bundle-file-input') as HTMLInputElement;

    fireEvent.change(input, { target: { files: [makeFile('bundle.zip', 100)] } });

    expect(screen.getByTestId('content-bundle-error')).toHaveTextContent('Invalid file type');
    expect(screen.getByTestId('content-bundle-install')).toBeDisabled();
  });

  it('uploads a valid bundle, reports progress, and shows a success toast with the manifest summary', async () => {
    vi.mocked(installContentBundleWithProgress).mockImplementation(async (_payload, onProgress) => {
      onProgress(50);
      onProgress(100);
      return {
        success: true,
        files: 3,
        directories: 3,
        bytes: 1234,
        perKind: { networks: 1, walks: 1, pcaps: 1 },
        message: 'Content bundle installed',
      };
    });

    renderWithToasts(<ContentBundleUploader />);
    const input = screen.getByTestId('content-bundle-file-input') as HTMLInputElement;
    fireEvent.change(input, { target: { files: [makeFile('bundle.tar.gz', 1024)] } });

    const installButton = screen.getByTestId('content-bundle-install');
    expect(installButton).not.toBeDisabled();
    fireEvent.click(installButton);

    await waitFor(() => expect(installContentBundleWithProgress).toHaveBeenCalledTimes(1));

    const toast = await screen.findByTestId('toast');
    expect(toast).toHaveTextContent('Content bundle installed');
    expect(toast).toHaveTextContent('1 networks, 1 walks, 1 pcaps');

    // Selection resets after a successful install.
    expect(screen.queryByText('bundle.tar.gz', { exact: false })).not.toBeInTheDocument();
  });

  it('shows the daemon failure beside Install until another file is chosen', async () => {
    vi.mocked(installContentBundleWithProgress).mockRejectedValue(
      new ApiError(
        'bundle is corrupt',
        400,
        'bundle_invalid',
        [{ field: 'manifest.json', reason: 'is missing' }],
        'REQ-3',
        'Rebuild the bundle with `niac library pack`.',
      ),
    );

    renderWithToasts(<ContentBundleUploader />);
    const input = screen.getByTestId('content-bundle-file-input') as HTMLInputElement;
    fireEvent.change(input, { target: { files: [makeFile('bundle.tar.gz', 1024)] } });
    fireEvent.click(screen.getByTestId('content-bundle-install'));

    const shown = await screen.findByTestId('content-bundle-install-error');
    expect(shown).toHaveTextContent('bundle is corrupt');
    expect(within(shown).getByTestId('action-error-details')).toHaveTextContent(
      'manifest.json is missing',
    );
    expect(within(shown).getByTestId('action-error-hint')).toHaveTextContent('niac library pack');
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-3');

    fireEvent.change(input, { target: { files: [makeFile('other.tar.gz', 2048)] } });
    expect(screen.queryByTestId('content-bundle-install-error')).not.toBeInTheDocument();
  });
});
