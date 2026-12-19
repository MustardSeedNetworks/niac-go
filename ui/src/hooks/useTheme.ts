import {
  createThemeStore,
  type ThemeState,
  useTheme as useSharedTheme,
} from '@mustardseednetworks/ui-shared/themeStore';
import { warnOnce } from '../utils/diagnostics';

/** niac's one theme store: the rail toggle and Settings read the same state. */
export const themeStore = createThemeStore({
  storageKey: 'niac-theme',
  onStorageRefused: (access, _key, error) => warnOnce(`theme-${access}`, error),
});

export const useTheme = (): ThemeState => useSharedTheme(themeStore);
