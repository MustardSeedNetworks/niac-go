import { setLanguage } from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { expect, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { signInAsAdministrator, withIsolatedDaemon } from './isolated-daemon';

/**
 * FR-NIAC-UI: an administrator backs the content library up, restores it and
 * downloads a support bundle from Settings, with no shell on the host. The
 * browser carries only session cookies, as a person's does: the step-up
 * refuses automation.
 */
test.use({ extraHTTPHeaders: {} });

test('an administrator backs up and restores the library from Settings', async ({
  page,
  context,
  request,
}, testInfo) => {
  const check = async (baseURL: string) => {
    await signInAsAdministrator(context, baseURL);
    await page.goto(`${baseURL}/runtime`);
    const openDaemonTab = async () => {
      await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
      await page.getByTestId('settings-drawer').getByRole('tab', { name: 'Daemon' }).click();
    };
    await openDaemonTab();
    await expect(page.getByTestId('health-library')).toContainText('OK');

    const bundle = page.waitForEvent('download');
    await page.getByTestId('support-bundle-download').click();
    expect((await bundle).suggestedFilename()).toMatch(/^niac-support-.*\.tar\.gz$/);

    const backup = page.waitForEvent('download');
    await page.getByTestId('library-backup-download').click();
    const file = testInfo.outputPath('library.tar.gz');
    await (await backup).saveAs(file);

    await page.getByTestId('library-restore-open').click();
    await page.getByTestId('library-restore-file').setInputFiles(file);
    await page.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
    await page.getByTestId('library-restore-confirm').click();
    await expect(page.getByTestId('library-restore-done')).toBeVisible();
    await page.getByTestId('library-restore-reload').click();

    await openDaemonTab();
    await expect(page.getByTestId('health-library')).toContainText('OK');
  };
  await withIsolatedDaemon(request, check, undefined, undefined, true, false, true);
});

test('says in the language of the page that a file is no backup', async ({
  page,
  context,
  request,
}) => {
  const check = async (baseURL: string) => {
    await signInAsAdministrator(context, baseURL);
    await setLanguage(page, 'niac-language', 'es');
    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
    await page.getByTestId('settings-drawer').getByRole('tab', { name: 'Daemon' }).click();
    await page.getByTestId('library-restore-open').click();
    await page.getByTestId('library-restore-file').setInputFiles({
      name: 'notes.tar.gz',
      mimeType: 'application/gzip',
      buffer: Buffer.from('not an archive'),
    });
    await page.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
    await page.getByTestId('library-restore-confirm').click();
    await expect(page.getByTestId('library-restore-dialog')).toContainText(
      'Ese archivo no es una copia de seguridad de la biblioteca de NIAC',
    );
  };
  await withIsolatedDaemon(request, check, undefined, undefined, true, false, true);
});
