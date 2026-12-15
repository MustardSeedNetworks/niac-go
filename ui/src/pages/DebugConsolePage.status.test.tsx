/**
 * DebugConsolePage.status.test.tsx — the stream's connection state is a status
 * to read while it holds, and an action only once it has dropped.
 */
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import '../i18n';
import { DebugConsolePage } from './DebugConsolePage';

const stream = vi.hoisted(() => ({ connected: true }));

vi.mock('../hooks/useEventSource', () => ({
  useLogStream: () => ({
    data: null,
    connected: stream.connected,
    error: null,
    close: vi.fn(),
    reconnect: vi.fn(),
  }),
}));

vi.mock('../hooks/useToast', () => ({ useToast: () => ({ addToast: vi.fn() }) }));

beforeEach(() => {
  stream.connected = true;
});

describe('debug console connection status', () => {
  it('says the stream is live as a status, not a button', () => {
    render(<DebugConsolePage />);

    const status = screen.getByTestId('debug-connection-status');
    expect(status).toHaveAttribute('role', 'status');
    expect(status).toHaveTextContent('Live');
    expect(screen.queryByRole('button', { name: 'Reconnect' })).not.toBeInTheDocument();
  });

  it('offers Reconnect, and no status, once the stream has dropped', () => {
    stream.connected = false;
    render(<DebugConsolePage />);

    expect(screen.getByRole('button', { name: 'Reconnect' })).toBe(
      screen.getByTestId('debug-connection-status'),
    );
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });
});
