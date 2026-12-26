/**
 * BpfFilterBar.test.tsx — Phase 5b: the "Invalid BPF filter expression"
 * alert must show the real libpcap compile error the API attaches as a
 * structured detail, not just the generic top-level message.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import '../i18n';
import { ApiError } from '../api/errors';
import { BpfFilterBar } from './BpfFilterBar';

const getCaptureFilter = vi.fn();
const setCaptureFilter = vi.fn();
const clearCaptureFilter = vi.fn();

vi.mock('../api/capture', () => ({
  getCaptureFilter: () => getCaptureFilter(),
  setCaptureFilter: (filter: string) => setCaptureFilter(filter),
  clearCaptureFilter: () => clearCaptureFilter(),
}));

describe('BpfFilterBar', () => {
  beforeEach(() => {
    getCaptureFilter.mockReset().mockResolvedValue({ active: false, filter: '' });
    setCaptureFilter.mockReset();
    clearCaptureFilter.mockReset();
  });

  it('shows the real libpcap compile error from the structured detail', async () => {
    setCaptureFilter.mockRejectedValue(
      new ApiError('Invalid BPF filter expression', 400, 'invalid_filter', [
        {
          field: 'filter',
          reason: "failed to set BPF filter: can't parse filter expression: syntax error",
        },
      ]),
    );

    render(<BpfFilterBar />);

    const input = await screen.findByPlaceholderText(/./);
    fireEvent.change(input, { target: { value: 'tcp port' } });
    fireEvent.click(screen.getByText('Apply'));

    await waitFor(() =>
      expect(screen.getByText(/can't parse filter expression: syntax error/)).toBeInTheDocument(),
    );
  });

  it('keeps a filter typed before the daemon names the one in force', async () => {
    let answer: (state: { active: boolean; filter: string }) => void = () => undefined;
    getCaptureFilter.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    render(<BpfFilterBar />);

    const input = screen.getByPlaceholderText(/./);
    fireEvent.change(input, { target: { value: 'udp port 53' } });
    await act(async () => answer({ active: true, filter: 'tcp port 80' }));

    expect(input).toHaveValue('udp port 53');
  });

  it('keeps what is typed while a filter is being applied', async () => {
    let answer: (state: { active: boolean; filter: string }) => void = () => undefined;
    setCaptureFilter.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    render(<BpfFilterBar />);

    const input = screen.getByPlaceholderText(/./);
    fireEvent.change(input, { target: { value: 'udp' } });
    fireEvent.click(screen.getByText('Apply'));
    fireEvent.change(input, { target: { value: 'udp port 53' } });
    await act(async () => answer({ active: true, filter: 'udp' }));

    expect(input).toHaveValue('udp port 53');
  });

  it('falls back to the generic message when the server sends no detail', async () => {
    setCaptureFilter.mockRejectedValue(new ApiError('Invalid BPF filter expression', 400));

    render(<BpfFilterBar />);

    const input = await screen.findByPlaceholderText(/./);
    fireEvent.change(input, { target: { value: 'garbage' } });
    fireEvent.click(screen.getByText('Apply'));

    await waitFor(() =>
      expect(screen.getByText('Invalid BPF filter expression')).toBeInTheDocument(),
    );
  });
});
vi.mock('../contexts/ScopeContext', () => ({ useActionPermission: () => ({ disabled: false }) }));
