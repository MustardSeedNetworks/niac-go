import type { Locator, Page } from '@playwright/test';
import { expect } from '@playwright/test';

/**
 * The sidebar has two surfaces — a mobile drawer and a desktop rail. The rail
 * stays in the DOM at every viewport, because the responsive classes toggle
 * display rather than mount, and the drawer renders the same body while it is
 * open. Every sidebar testid then exists twice, and an unscoped
 * getByTestId('sidebar-help-button') trips strict mode.
 *
 * So a spec has to say which surface it means. That is the point: a test that
 * does not know whether it is driving the phone drawer or the desktop rail is
 * not testing either of them.
 */
export type SidebarSurface = 'mobile' | 'desktop';

/** The sidebar container for one surface; chain getByTestId off it. */
export function sidebar(page: Page, surface: SidebarSurface = 'desktop'): Locator {
  return page.getByTestId(`sidebar-${surface}`);
}

/** Resolves once the drawer's slide transition, if one is running, has finished. */
async function drawerSettled(drawer: Locator): Promise<void> {
  await drawer.evaluate((el) =>
    Promise.all(el.getAnimations().map((animation) => animation.finished.catch(() => undefined))),
  );
}

/**
 * Opens the mobile drawer via the top bar's toggle, and does not return until
 * it has finished sliding in.
 *
 * The drawer is translated off-screen, not unmounted, so `toBeVisible` is true
 * from the first frame of its 300ms slide and a click inside it then fails
 * with "element is outside of the viewport". The toggle also FLIPS state, so
 * pressing it on a drawer that is already open (or still closing after a
 * navigation) closes it. Both are answered from the real state rather than by
 * sampling the drawer's position over time: the toggle's aria-expanded says
 * whether React holds the drawer open, and the transition's own `finished`
 * promise says when it has stopped moving.
 */
export async function openMobileSidebar(page: Page): Promise<Locator> {
  const drawer = sidebar(page, 'mobile');
  const toggle = page.getByTestId('mobile-menu-toggle');

  await drawerSettled(drawer);
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') {
    await toggle.click();
  }
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await drawerSettled(drawer);
  await expect
    .poll(async () => (await drawer.boundingBox())?.x ?? Number.NEGATIVE_INFINITY, {
      message: 'mobile drawer never finished sliding into view',
    })
    .toBeGreaterThanOrEqual(0);

  return drawer;
}

/** Choose a scenario in the rail footer's product control, which is a menu of radio items. */
export async function chooseSession(rail: Locator, id: string): Promise<void> {
  await rail.getByTestId('rail-product-slot').click();
  await rail.getByRole('menuitemradio', { name: id }).click();
}
