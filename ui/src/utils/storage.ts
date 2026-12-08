import { warnOnce } from './diagnostics';

export function safeGetItem(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch (error) {
    warnOnce(`storage-read:${key}`, error);
    return null;
  }
}

export function safeSetItem(key: string, value: string): boolean {
  try {
    localStorage.setItem(key, value);
    return true;
  } catch (error) {
    // A full quota or a browser that will not store: the value lasts this visit only.
    warnOnce(`storage-write:${key}`, error);
    return false;
  }
}
