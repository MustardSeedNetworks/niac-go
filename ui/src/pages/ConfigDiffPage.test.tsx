/**
 * ConfigDiffPage.test.tsx
 *
 * The two sides of the comparison are named before anything is uploaded, so an
 * operator knows which file goes where.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import { ConfigDiffPage } from './ConfigDiffPage';

const mergeConfigs = vi.fn();
vi.mock('../api/client', () => ({
  mergeConfigs: (payload: unknown) => mergeConfigs(payload),
}));
vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

async function runServerMerge() {
  const { container } = render(<ConfigDiffPage />);
  for (const name of ['base.yaml', 'overlay.yaml']) {
    const input = container.querySelector<HTMLInputElement>('input[type="file"]');
    if (!input) throw new Error('no upload input left');
    fireEvent.change(input, { target: { files: [new File([`# ${name}`], name)] } });
    await waitFor(() => expect(input).not.toBeInTheDocument());
  }
  fireEvent.click(screen.getByText('Run server merge'));
}

describe('ConfigDiffPage', () => {
  it('names the original and the modified panel before any upload', () => {
    render(<ConfigDiffPage />);

    expect(screen.getByTestId('diff-panel-original-title')).toHaveTextContent('Original File');
    expect(screen.getByTestId('diff-panel-modified-title')).toHaveTextContent('Modified File');
  });

  describe('server merge', () => {
    beforeEach(() => {
      mergeConfigs.mockReset();
      vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:merged');
      vi.spyOn(URL, 'revokeObjectURL').mockReturnValue(undefined);
      vi.spyOn(HTMLAnchorElement.prototype, 'click').mockReturnValue(undefined);
    });
    afterEach(() => {
      vi.restoreAllMocks();
    });

    it('names what the overlay replaced', async () => {
      mergeConfigs.mockResolvedValue({
        merged: 'devices: []',
        baseDevices: 2,
        overlayDevices: 1,
        mergedDevices: 2,
        replaced: [
          { section: 'devices', name: 'r1' },
          { section: 'capture_playbacks', name: '' },
        ],
      });
      await runServerMerge();

      expect(
        await screen.findByText(/Replaced by the overlay: devices r1, capture_playbacks$/),
      ).toBeInTheDocument();
    });

    it('lists why two files were not merged', async () => {
      mergeConfigs.mockRejectedValue(
        new ApiError('The two configurations conflict.', 409, 'conflict', [
          { field: 'devices[1].ips[0]', reason: 'duplicate IP address 10.0.0.1' },
        ]),
      );
      await runServerMerge();

      expect(await screen.findByText(/duplicate IP address 10\.0\.0\.1$/)).toBeInTheDocument();
    });
  });
});
