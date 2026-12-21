import { renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { getPasskeyOrigin } from '../api/auth';
import { passkeyAvailability, usePasskeyOrigin } from './usePasskeyOrigin';

vi.mock('../api/auth', () => ({ getPasskeyOrigin: vi.fn() }));

describe('passkeyAvailability', () => {
  it.each([
    ['', 'https://localhost:8445', { status: 'off' }],
    ['https://localhost:8445', 'https://localhost:8445', { status: 'available' }],
    [
      'https://localhost:8445',
      'https://127.0.0.1:8445',
      { status: 'wrong-origin', origin: 'https://localhost:8445' },
    ],
    [
      'https://niac.example.com',
      'https://niac.example.com:8445',
      { status: 'wrong-origin', origin: 'https://niac.example.com' },
    ],
  ])('origin %j on a page at %j', (origin, page, want) => {
    expect(passkeyAvailability(origin, page)).toEqual(want);
  });
});

describe('usePasskeyOrigin', () => {
  it('compares the daemon origin with this page', async () => {
    vi.mocked(getPasskeyOrigin).mockResolvedValueOnce(window.location.origin);
    const { result } = renderHook(() => usePasskeyOrigin());
    expect(result.current).toEqual({ status: 'loading' });
    await waitFor(() => expect(result.current).toEqual({ status: 'available' }));
  });

  it('treats an unreadable answer as passkeys off', async () => {
    vi.mocked(getPasskeyOrigin).mockRejectedValueOnce(new Error('offline'));
    const { result } = renderHook(() => usePasskeyOrigin());
    await waitFor(() => expect(result.current).toEqual({ status: 'off' }));
  });
});
