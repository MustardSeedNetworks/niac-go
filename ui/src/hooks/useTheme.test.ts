/**
 * niac's wiring of the shared theme store: its storage key, and one store for
 * every caller. The store's own behaviour is tested in ui-shared.
 */
import { setSystemColorScheme } from '@mustardseednetworks/ui-shared/test/browserStubs';
import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { themeStore, useTheme } from './useTheme';

describe('useTheme', () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.classList.remove('dark');
    setSystemColorScheme('light');
  });

  it.each([
    { stored: 'dark', dark: true },
    { stored: 'light', dark: false },
  ])('applies a stored "$stored" niac-theme before React mounts', ({ stored, dark }) => {
    setSystemColorScheme(dark ? 'light' : 'dark');
    window.localStorage.setItem('niac-theme', stored);
    themeStore.applyStoredTheme();
    expect(document.documentElement.classList.contains('dark')).toBe(dark);
  });

  it('persists a choice under niac-theme', () => {
    const { result } = renderHook(() => useTheme());
    act(() => result.current.setTheme('dark'));
    expect(window.localStorage.getItem('niac-theme')).toBe('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);
  });

  it('is one store: a second caller sees a change made by the first', () => {
    const settings = renderHook(() => useTheme());
    const rail = renderHook(() => useTheme());
    act(() => rail.result.current.toggleTheme());
    expect(settings.result.current.theme).toBe('dark');
  });
});
