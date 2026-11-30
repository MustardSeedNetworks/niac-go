import { useCallback, useState } from 'react';
import { safeGetItem, safeSetItem } from '../utils/storage';
import { isTimeDisplayMode, type TimeDisplayMode } from '../utils/time-display';

const STORAGE_KEY = 'niac-capture-time-format';

function loadMode(): TimeDisplayMode {
  const stored = safeGetItem(STORAGE_KEY);
  // Wireshark's default: seconds since the beginning of the capture.
  return stored && isTimeDisplayMode(stored) ? stored : 'relative';
}

/** The packet list's time format, remembered per browser as Wireshark remembers it. */
export function useTimeDisplay() {
  const [mode, setModeState] = useState<TimeDisplayMode>(loadMode);
  const setMode = useCallback((next: TimeDisplayMode) => {
    setModeState(next);
    safeSetItem(STORAGE_KEY, next);
  }, []);
  return { mode, setMode } as const;
}
