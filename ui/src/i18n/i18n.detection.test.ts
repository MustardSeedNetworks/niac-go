/**
 * i18n.detection.test.ts — the language the app boots in. Each test loads a
 * fresh copy of the module, because detection runs once at import.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const originalDocLang = document.documentElement.lang;

beforeEach(() => {
  window.localStorage.removeItem('niac-language');
  vi.resetModules();
});

afterEach(() => {
  window.localStorage.removeItem('niac-language');
  document.documentElement.lang = originalDocLang;
});

describe('language detection at boot', () => {
  it('starts in English with <html lang="en"> when nothing is stored', async () => {
    const { default: fresh } = await import('./index');

    expect(fresh.language).toBe('en');
    expect(document.documentElement.lang).toBe('en');
    expect(fresh.t('pages:dashboard.label')).toBe('Dashboard');
  });

  it('starts in Spanish from the stored niac-language, and <html lang> follows', async () => {
    window.localStorage.setItem('niac-language', 'es');

    const { default: fresh } = await import('./index');

    expect(fresh.language).toBe('es');
    expect(document.documentElement.lang).toBe('es');
    expect(fresh.t('pages:dashboard.title')).toBe('Panel');
  });
});
