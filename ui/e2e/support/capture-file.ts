import { gzipSync } from 'node:zlib';

const PCAP_HEADER_BYTES = 24;
const RECORD_HEADER_BYTES = 16;
const TAR_BLOCK_BYTES = 512;
const ETHERNET = 1;
const FIRST_FRAME_AT = 1_796_040_000;

/** A classic little-endian pcap of Ethernet frames, one second apart. */
export function pcapOf(frames: readonly Buffer[]): Buffer {
  const header = Buffer.alloc(PCAP_HEADER_BYTES);
  header.writeUInt32LE(0xa1b2c3d4, 0);
  header.writeUInt16LE(2, 4);
  header.writeUInt16LE(4, 6);
  header.writeUInt32LE(65535, 16);
  header.writeUInt32LE(ETHERNET, 20);
  const records = frames.flatMap((frame, index) => {
    const record = Buffer.alloc(RECORD_HEADER_BYTES);
    record.writeUInt32LE(FIRST_FRAME_AT + index, 0);
    record.writeUInt32LE(frame.length, 8);
    record.writeUInt32LE(frame.length, 12);
    return [record, frame];
  });
  return Buffer.concat([header, ...records]);
}

/** A gzip-tar holding one file, the shape of a content bundle. */
export function bundleOf(path: string, content: Buffer): Buffer {
  const header = Buffer.alloc(TAR_BLOCK_BYTES);
  header.write(path, 0);
  header.write('0000644\0', 100);
  header.write('0000000\0', 108);
  header.write('0000000\0', 116);
  header.write(`${content.length.toString(8).padStart(11, '0')}\0`, 124);
  header.write('00000000000\0', 136);
  header.write('        ', 148);
  header.write('0', 156);
  header.write('ustar\0', 257);
  header.write('00', 263);
  const checksum = header.reduce((sum, byte) => sum + byte, 0);
  header.write(`${checksum.toString(8).padStart(6, '0')}\0 `, 148);
  const padding = Buffer.alloc(
    (TAR_BLOCK_BYTES - (content.length % TAR_BLOCK_BYTES)) % TAR_BLOCK_BYTES,
  );
  return gzipSync(Buffer.concat([header, content, padding, Buffer.alloc(2 * TAR_BLOCK_BYTES)]));
}
