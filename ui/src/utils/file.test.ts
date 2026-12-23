/** Tests for the file helpers. */

import { afterEach, describe, expect, it, vi } from 'vitest';
import { fileToBase64, fileToText } from './file';

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('fileToText', () => {
  it('resolves with the file contents', async () => {
    await expect(fileToText(new File(['hello'], 'a.txt'))).resolves.toBe('hello');
  });

  it('rejects when the read fails', async () => {
    vi.spyOn(FileReader.prototype, 'readAsText').mockImplementation(function (this: FileReader) {
      this.onerror?.(new ProgressEvent('error') as ProgressEvent<FileReader>);
    });

    await expect(fileToText(new File(['x'], 'a.txt'))).rejects.toBeDefined();
  });
});

describe('fileToBase64', () => {
  it('strips the data URL prefix', async () => {
    const encoded = await fileToBase64(new File(['hello'], 'a.txt'));

    expect(encoded).toBe(btoa('hello'));
    expect(encoded).not.toContain(',');
  });

  it('returns the raw result when there is no data URL prefix', async () => {
    vi.spyOn(FileReader.prototype, 'readAsDataURL').mockImplementation(function (this: FileReader) {
      Object.defineProperty(this, 'result', { value: 'no-prefix', configurable: true });
      this.onload?.(new ProgressEvent('load') as ProgressEvent<FileReader>);
    });

    await expect(fileToBase64(new File(['x'], 'a.txt'))).resolves.toBe('no-prefix');
  });

  it('rejects with a descriptive error when the read fails', async () => {
    vi.spyOn(FileReader.prototype, 'readAsDataURL').mockImplementation(function (this: FileReader) {
      this.onerror?.(new ProgressEvent('error') as ProgressEvent<FileReader>);
    });

    await expect(fileToBase64(new File(['x'], 'a.txt'))).rejects.toThrow('Failed to read file');
  });
});
