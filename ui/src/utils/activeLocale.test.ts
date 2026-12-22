import { afterEach, describe, expect, it } from 'vitest';
import i18n from '../i18n';
import { formatClock, formatDay, formatNumber, formatTime } from './format';

afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('formatters without an explicit locale', () => {
  const at = new Date(2026, 8, 7, 15, 4, 5);

  it("follow NIAC's language, not the browser's", async () => {
    expect(formatDay(at)).toBe('9/7/2026');
    expect(formatClock(at)).toMatch(/3:04:05\sPM/);

    await i18n.changeLanguage('es');
    expect(formatDay(at)).toBe('7/9/2026');
    expect(formatClock(at)).toBe('15:04:05');
    expect(formatTime(at)).toBe('7/9/2026, 15:04:05');
    expect(formatNumber(17918)).toBe('17.918');
  });
});
