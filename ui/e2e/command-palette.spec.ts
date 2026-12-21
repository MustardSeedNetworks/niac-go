import { expect, test } from '@playwright/test';

/**
 * The command palette as the shell mounts it: Ctrl+K (Cmd+K on macOS) opens it,
 * a page jump navigates, and an action reaches the drawer it names.
 */
test('the command palette jumps to a page and opens Settings', async ({ page }) => {
  const title = page.getByTestId('page-header-title');
  await page.goto('/devices');
  await expect(title).toHaveText(/devices$/i);

  // cmdk's dialog element has no box of its own; its search field is what shows.
  const palette = page.getByRole('dialog', { name: 'Command palette' });
  const search = palette.getByRole('combobox');
  await page.keyboard.press('ControlOrMeta+k');
  await expect(search).toBeVisible();
  await search.fill('topology');
  await palette.getByRole('option', { name: /topology/i }).click();
  await expect(search).toBeHidden();
  await expect(page).toHaveURL(/\/topology$/);
  await expect(title).toHaveText(/topology/i);

  await page.keyboard.press('ControlOrMeta+k');
  await palette.getByRole('option', { name: 'Open Settings' }).click();
  await expect(page.getByTestId('settings-drawer')).toBeVisible();
});
