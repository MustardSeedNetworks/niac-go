/**
 * StreamView.test.tsx — direction glyphs.
 *
 * Regression coverage for direction being conveyed by color alone, which
 * fails for colorblind users. Each stream segment must render a text glyph
 * (independent of color) indicating client-to-server vs server-to-client.
 */
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import '../i18n';
import { goldenPacket } from '../test/capturePackets';
import { StreamView } from './StreamView';

// The SNMP exchange from the golden capture: 192.0.2.1:50000 asks, 192.0.2.10:161 answers.
const request = goldenPacket('SNMP', 0);
const response = goldenPacket('SNMP', 1);

describe('StreamView — direction glyphs', () => {
  it('renders a client-to-server glyph for segments from the client endpoint', () => {
    render(
      <StreamView packets={[request]} clientEndpoint="192.0.2.1:50000" onClose={() => undefined} />,
    );

    const glyphs = screen.getAllByTestId('stream-direction-glyph');
    expect(glyphs).toHaveLength(1);
    expect(glyphs[0]).toHaveTextContent('→');
    expect(glyphs[0]).toHaveAttribute('aria-label', 'Client to server');
  });

  it('renders a server-to-client glyph for segments from a different endpoint', () => {
    render(
      <StreamView
        packets={[response]}
        clientEndpoint="192.0.2.1:50000"
        onClose={() => undefined}
      />,
    );

    const glyphs = screen.getAllByTestId('stream-direction-glyph');
    expect(glyphs).toHaveLength(1);
    expect(glyphs[0]).toHaveTextContent('←');
    expect(glyphs[0]).toHaveAttribute('aria-label', 'Server to client');
  });
});
