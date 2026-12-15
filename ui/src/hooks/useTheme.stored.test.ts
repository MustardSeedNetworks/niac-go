import { renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetThemeStore, useTheme } from './useTheme';

describe('useTheme — stored preference', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.classList.remove('dark');
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each([
    { stored: 'dark', dark: true },
    { stored: 'light', dark: false },
  ])(
    'applies a stored "$stored" theme to <html> even when the OS prefers the other',
    ({ stored, dark }) => {
      vi.stubGlobal('matchMedia', (query: string) => ({
        matches: !dark,
        media: query,
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
      }));
      window.matchMedia = globalThis.matchMedia;
      window.localStorage.setItem('niac-theme', stored);
      resetThemeStore();

      const { result } = renderHook(() => useTheme());

      expect(result.current.theme).toBe(stored);
      expect(document.documentElement.classList.contains('dark')).toBe(dark);
    },
  );
});
