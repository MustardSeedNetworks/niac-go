/**
 * Vitest setup: jest-dom matchers, the real locale files, the shared missing-key
 * gate and the shared browser stubs.
 */

import '@testing-library/jest-dom/vitest';
import { ReadableStream, TransformStream, WritableStream } from 'node:stream/web';
import {
  installBrowserStubs,
  installMemoryStorage,
} from '@mustardseednetworks/ui-shared/test/browserStubs';
import { installMissingKeyGate } from '@mustardseednetworks/ui-shared/test/i18nMissingKeyGate';
import { installProcessGuard } from '@mustardseednetworks/ui-shared/test/processGuard';
import { configure } from '@testing-library/react';
import i18next from 'i18next';

// The real locale files, so a test asserting on visible text asserts on the
// shipped copy. Without them <Trans> and t() render nothing.
import '../i18n';

// How long findBy and waitFor keep looking. The default second covers a render,
// not a page whose module is compiled on demand while other work has the
// machine; a wait still ends as soon as it is met.
configure({ asyncUtilTimeout: 10_000 });

installMissingKeyGate(i18next);
installBrowserStubs();
// Node's own webstorage global can shadow jsdom's window.localStorage, which
// breaks zustand `persist` stores (ui-store); an in-memory Storage behaves as
// the browser does.
installMemoryStorage();
// jsdom has no streams, which every browser has and useEventSource reads.
Object.assign(globalThis, { ReadableStream, TransformStream, WritableStream });
// Files share a worker, so one that changes Node's process fails.
installProcessGuard();
