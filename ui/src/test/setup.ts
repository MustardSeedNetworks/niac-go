/**
 * Vitest setup: jest-dom matchers, the real locale files, the shared missing-key
 * gate and the shared browser stubs.
 */

import '@testing-library/jest-dom/vitest';
import {
  installBrowserStubs,
  installMemoryStorage,
} from '@mustardseednetworks/ui-shared/test/browserStubs';
import { installMissingKeyGate } from '@mustardseednetworks/ui-shared/test/i18nMissingKeyGate';
import i18next from 'i18next';

// The real locale files, so a test asserting on visible text asserts on the
// shipped copy. Without them <Trans> and t() render nothing.
import '../i18n';

installMissingKeyGate(i18next);
installBrowserStubs();
// Node's own webstorage global can shadow jsdom's window.localStorage, which
// breaks zustand `persist` stores (ui-store); an in-memory Storage behaves as
// the browser does.
installMemoryStorage();
