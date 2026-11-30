import { render } from '@testing-library/react';
import { createRef } from 'react';
import { describe, expect, it, vi } from 'vitest';
import '../../i18n';
import type { CapturePacket } from '../../api/packet-types';
import { goldenPackets } from '../../test/capturePackets';
import { PacketTable } from './PacketTable';

function table(packets: CapturePacket[], scrollRef = createRef<HTMLDivElement>()) {
  return (
    <PacketTable
      packets={packets}
      byNumber={() => undefined}
      selectedId={null}
      onSelect={vi.fn()}
      onContextMenu={vi.fn()}
      rowStyle={() => undefined}
      timeMode="relative"
      autoScroll
      scrollRef={scrollRef}
      gridRef={createRef()}
      onKeyDown={vi.fn()}
      emptyText="none"
    />
  );
}

describe('PacketTable auto-scroll', () => {
  it('keeps following once the buffer is full and the count stops changing', () => {
    const golden = goldenPackets();
    const scrollRef = createRef<HTMLDivElement>();
    const { rerender } = render(table(golden.slice(0, 5), scrollRef));
    const scroller = scrollRef.current as HTMLDivElement;
    Object.defineProperty(scroller, 'scrollHeight', { value: 900, configurable: true });
    scroller.scrollTop = 0;
    // Same length, newer frames: the oldest was evicted as one arrived.
    rerender(table(golden.slice(1, 6), scrollRef));
    expect(scroller.scrollTop).toBe(900);
  });
});
