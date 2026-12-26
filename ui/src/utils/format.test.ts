import { afterEach, describe, expect, it } from 'vitest';
import i18n from '../i18n';
import {
  formatBytes,
  formatDuration,
  formatNumber,
  formatRelativeTime,
  formatRoom,
  formatUptime,
  getErrorMessage,
} from './format';

describe('formatNumber', () => {
  it('formats integers with locale separators', () => {
    expect(formatNumber(1000)).toBe('1,000');
    expect(formatNumber(1000000)).toBe('1,000,000');
  });

  it('handles zero', () => {
    expect(formatNumber(0)).toBe('0');
  });

  it('handles negative numbers', () => {
    expect(formatNumber(-1500)).toBe('-1,500');
  });
});

describe('formatRoom', () => {
  it.each([
    [300 * 2 ** 20 + 1, 'en-US', '301 MB'],
    [1.41 * 2 ** 30, 'en-US', '1.5 GB'],
    [1.41 * 2 ** 30, 'es-ES', '1,5 GB'],
  ])('rounds %d bytes up', (bytes, locale, text) => {
    expect(formatRoom(bytes, locale)).toBe(text);
  });
});

describe('formatDuration', () => {
  it.each([
    [762_887, '12 min 42 sec'],
    [1_000, '1 sec'],
    [60_000, '1 min'],
    [3_725_000, '1 hr 2 min 5 sec'],
    [400, '0 sec'],
    [0, '0 sec'],
  ])('formats %d ms as %s', (ms, expected) => {
    expect(formatDuration(ms, 'en-US')).toBe(expected);
  });

  it('reads in the requested locale', () => {
    expect(formatDuration(762_887, 'es-ES')).toBe('12 min 42 s');
  });

  it('returns a dash for a value that is not a duration', () => {
    expect(formatDuration(Number.NaN)).toBe('\u2014');
    expect(formatDuration(-1)).toBe('\u2014');
  });
});

describe('formatRelativeTime', () => {
  it('returns dash for empty input', () => {
    expect(formatRelativeTime('')).toBe('\u2014');
  });

  it('returns just now for future timestamps', () => {
    const future = new Date(Date.now() + 60000).toISOString();
    expect(formatRelativeTime(future)).toBe('just now');
  });

  it('returns seconds ago for recent timestamps', () => {
    const recent = new Date(Date.now() - 30000).toISOString();
    expect(formatRelativeTime(recent)).toBe('30s ago');
  });

  it('returns minutes ago', () => {
    const fiveMinAgo = new Date(Date.now() - 300000).toISOString();
    expect(formatRelativeTime(fiveMinAgo)).toBe('5m ago');
  });

  it('returns hours ago', () => {
    const twoHoursAgo = new Date(Date.now() - 7200000).toISOString();
    expect(formatRelativeTime(twoHoursAgo)).toBe('2h ago');
  });

  it('returns days ago', () => {
    const threeDaysAgo = new Date(Date.now() - 259200000).toISOString();
    expect(formatRelativeTime(threeDaysAgo)).toBe('3d ago');
  });

  // Phase 5 added an optional locale parameter that swaps the English
  // "Ns ago" output for the Intl.RelativeTimeFormat localized form.
  describe('with locale', () => {
    it('renders Spanish form when locale is es-ES', () => {
      const fiveMinAgo = new Date(Date.now() - 300000).toISOString();
      const out = formatRelativeTime(fiveMinAgo, 'es-ES');
      // Intl uses the locale's standard relative-time phrasing. Don't
      // assert exact ICU output (varies by Node/Intl version); assert
      // it's Spanish-shaped (contains 'hace' or 'minuto') and not the
      // English fallback ('m ago').
      expect(out).not.toContain('ago');
      expect(out.toLowerCase()).toMatch(/(hace|minuto)/);
    });

    it('renders English form when locale is en-US', () => {
      const twoHoursAgo = new Date(Date.now() - 7200000).toISOString();
      const out = formatRelativeTime(twoHoursAgo, 'en-US');
      // Intl en-US uses "2 hours ago" not the terse "2h ago" fallback.
      expect(out).toMatch(/2\s+(hours?|hr)/i);
      expect(out).toContain('ago');
    });

    it('falls back to terse English when locale is omitted', () => {
      const twoHoursAgo = new Date(Date.now() - 7200000).toISOString();
      expect(formatRelativeTime(twoHoursAgo)).toBe('2h ago');
    });
  });
});

describe('formatBytes', () => {
  it('returns 0 B for zero', () => {
    expect(formatBytes(0)).toBe('0 B');
  });

  it('returns 0 B for negative', () => {
    expect(formatBytes(-100)).toBe('0 B');
  });

  it('returns 0 B for NaN', () => {
    expect(formatBytes(Number.NaN)).toBe('0 B');
  });

  it('formats bytes', () => {
    expect(formatBytes(512)).toBe('512 B');
  });

  it('formats kilobytes', () => {
    expect(formatBytes(1024)).toBe('1.0 KB');
    expect(formatBytes(1536)).toBe('1.5 KB');
  });

  it('formats megabytes', () => {
    expect(formatBytes(1048576)).toBe('1.0 MB');
    expect(formatBytes(15728640)).toBe('15 MB');
  });

  it('formats gigabytes', () => {
    expect(formatBytes(1073741824)).toBe('1.0 GB');
  });
});

describe('formatUptime', () => {
  it('formats seconds only', () => {
    expect(formatUptime(45)).toBe('45s');
  });

  it('formats minutes and seconds', () => {
    expect(formatUptime(90)).toBe('1m 30s');
  });

  it('formats hours and minutes', () => {
    expect(formatUptime(3700)).toBe('1h 1m');
  });

  it('formats days and hours', () => {
    expect(formatUptime(90000)).toBe('1d 1h');
  });
});

describe('getErrorMessage', () => {
  it('extracts message from Error instances', () => {
    expect(getErrorMessage(new Error('test error'))).toBe('test error');
  });

  it('returns string errors directly', () => {
    expect(getErrorMessage('string error')).toBe('string error');
  });

  it('returns default message for other types', () => {
    expect(getErrorMessage(42)).toBe('An unknown error occurred');
    expect(getErrorMessage(null)).toBe('An unknown error occurred');
    expect(getErrorMessage(undefined)).toBe('An unknown error occurred');
  });

  it('translates its fallback with the active language', async () => {
    await i18n.changeLanguage('es');

    // Every toast and eight useApiResource consumers inherit this string, so
    // an English literal here leaks into a Spanish UI at every failure.
    expect(getErrorMessage(42)).toBe('Ocurrió un error desconocido');
  });

  it('prefers an explicit fallback over the translated default', () => {
    expect(getErrorMessage(42, 'could not reach the daemon')).toBe('could not reach the daemon');
  });
});

afterEach(async () => {
  await i18n.changeLanguage('en');
});
