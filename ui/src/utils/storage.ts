import { createSafeStorage } from '@mustardseednetworks/ui-shared/storage';
import { warnOnce } from './diagnostics';

export const safeStorage = createSafeStorage((access, key, error) =>
  warnOnce(`storage-${access}:${key}`, error),
);

export const { getItem: safeGetItem, setItem: safeSetItem } = safeStorage;
