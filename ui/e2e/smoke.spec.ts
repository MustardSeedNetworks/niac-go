import { expect, test } from '@playwright/test';

/**
 * Smoke: the one check that needs the real daemon. The shell, the Help and
 * Settings drawers and the version badge render in Vitest (App.shell.test.tsx,
 * App.drawers.test.tsx, HelpDrawer.about.test.tsx); that every route's header
 * renders is App.primaryAction.test.tsx.
 */

const VERSION_KEYS = ['version', 'commit', 'buildTime', 'uiBuildHash'] as const;

test.describe('smoke @ unauthenticated', { tag: '@smoke' }, () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test('GET /__version returns canonical build metadata', async ({ request }) => {
    const res = await request.get('/__version');
    expect(res.status()).toBe(200);
    const body = await res.json();
    for (const k of VERSION_KEYS) {
      expect(body[k], `missing ${k} in /__version`).toBeTruthy();
      expect(typeof body[k]).toBe('string');
    }
  });
});
