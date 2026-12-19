import { createSafeStorage } from '@mustardseednetworks/ui-shared/storage';
import { warnOnce } from './diagnostics';

export const { getItem: safeGetItem, setItem: safeSetItem } = createSafeStorage(
  (access, key, error) => warnOnce(`storage-${access}:${key}`, error),
);
