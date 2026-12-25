import type { Locator, Page } from '@playwright/test';
import { expect } from '@playwright/test';

/**
 * The sidebar has two surfaces — a mobile drawer and a desktop rail. The rail
 * stays in the DOM at every viewport, because the responsive classes toggle
 * display rather than mount, and the drawer repeats its links and footer while
 * it is open. Every such testid then exists twice, and an unscoped
 * getByTestId('rail-help') trips strict mode.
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

/** Opens the phone menu from the top bar. */
export async function openMobileSidebar(page: Page): Promise<Locator> {
  const drawer = sidebar(page, 'mobile');
  await page.getByTestId('mobile-menu-toggle').click();
  await expect(drawer).toBeVisible();
  return drawer;
}

/** Choose a scenario in the rail footer's product control, which is a menu of radio items. */
export async function chooseSession(rail: Locator, id: string): Promise<void> {
  await rail.getByTestId('rail-product-slot').click();
  await rail.getByRole('menuitemradio', { name: id }).click();
}
