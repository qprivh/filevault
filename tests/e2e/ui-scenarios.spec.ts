import { test, expect, Page } from '@playwright/test';

async function login(page: Page) {
  await page.goto('/');
  await page.fill('#login-email', 'nurly@test.com');
  await page.fill('#login-password', '123456');
  await page.click('button:has-text("Login →")');
  await expect(page.locator('.topbar-logo')).toBeVisible({ timeout: 8000 });
}

async function uploadDummyFile(page: Page, name: string, content: string) {
  await page.click('text=Upload');
  await page.locator('#file-input').setInputFiles({
    name, mimeType: 'text/plain', buffer: Buffer.from(content),
  });
  await page.locator('#upload-submit-btn').click();
  await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 8000 });
  await page.evaluate(() => {
    const m = document.getElementById('history-modal');
    if (m) m.classList.remove('open');
  });
  await page.click('text=My Files');
  await page.waitForTimeout(500);
}

test.describe('File Details Modal', () => {

  test('open FileDetails shows Overview tab', async ({ page }) => {
    await login(page);
    const filename = `overview_${Date.now()}.txt`;
    await uploadDummyFile(page, filename, 'overview test');

    const card = page.locator(`.file-card:has-text("${filename}")`);
    await expect(card).toBeVisible({ timeout: 5000 });
    await card.click();
    await expect(page.locator('#filedetails-modal')).toHaveClass(/open/);
    await expect(page.locator('#fd-tab-overview')).toHaveClass(/active/);
    await expect(page.locator('#fd-overview')).toBeVisible();
    await expect(page.locator('#fd-filename')).toContainText(filename);
    await expect(page.locator('#fd-meta')).toContainText('v1');

    await page.locator('#filedetails-modal .modal-close').click();
    await expect(page.locator('#filedetails-modal')).not.toHaveClass(/open/);
  });

  test('FileDetails History tab shows versions', async ({ page }) => {
    await login(page);
    const filename = `history_test_${Date.now()}.txt`;
    await uploadDummyFile(page, filename, 'history test');

    const card = page.locator(`.file-card:has-text("${filename}")`);
    await expect(card).toBeVisible({ timeout: 5000 });
    await card.click();
    await expect(page.locator('#filedetails-modal')).toHaveClass(/open/);
    await page.locator('#fd-tab-history').click();
    await expect(page.locator('#fd-history')).toBeVisible();
    await page.waitForTimeout(500);

    const versionItems = page.locator('.version-item');
    await expect(versionItems.first()).toBeVisible({ timeout: 5000 });
    await expect(versionItems.first()).toContainText(/Version 1|v1/i);
  });

  test('FileDetails History has revert button', async ({ page }) => {
    await login(page);
    const filename = `revert_test_${Date.now()}.txt`;
    await uploadDummyFile(page, filename, 'revert test');

    const card = page.locator(`.file-card:has-text("${filename}")`);
    await expect(card).toBeVisible({ timeout: 5000 });
    await card.click();
    await expect(page.locator('#filedetails-modal')).toHaveClass(/open/);
    await page.locator('#fd-tab-history').click();
    await page.waitForTimeout(500);

    const revertBtn = page.locator('.version-item .btn-icon').first();
    await expect(revertBtn).toBeVisible();
    await expect(revertBtn).toHaveAttribute('data-tooltip', 'Revert to this version');
  });

  test('FileDetails Sharing tab loads', async ({ page }) => {
    await login(page);
    const filename = `sharing_test_${Date.now()}.txt`;
    await uploadDummyFile(page, filename, 'sharing test');

    const card = page.locator(`.file-card:has-text("${filename}")`);
    await expect(card).toBeVisible({ timeout: 5000 });
    await card.click();
    await expect(page.locator('#filedetails-modal')).toHaveClass(/open/);
    await page.locator('#fd-tab-sharing').click();
    await expect(page.locator('#fd-sharing')).toBeVisible();
    await page.waitForTimeout(500);
    await expect(page.locator('button:has-text("Share with user")')).toBeVisible({ timeout: 5000 });
  });

  test('close FileDetails with X', async ({ page }) => {
    await login(page);
    const filename = `close_test_${Date.now()}.txt`;
    await uploadDummyFile(page, filename, 'close test');

    const card = page.locator(`.file-card:has-text("${filename}")`);
    await expect(card).toBeVisible({ timeout: 5000 });
    await card.click();
    await expect(page.locator('#filedetails-modal')).toHaveClass(/open/);
    await page.locator('#filedetails-modal .modal-close').click();
    await expect(page.locator('#filedetails-modal')).not.toHaveClass(/open/);
  });

});

test.describe('Delete File', () => {

  test('delete confirmation modal appears', async ({ page }) => {
    await login(page);
    const filename = `delete_test_${Date.now()}.txt`;
    await uploadDummyFile(page, filename, 'delete test');

    const card = page.locator(`.file-card:has-text("${filename}")`);
    await expect(card).toBeVisible({ timeout: 5000 });
    const deleteBtn = card.locator('.btn-icon.danger[data-tooltip="Delete"]');
    await expect(deleteBtn).toBeVisible();
    await deleteBtn.click();

    await expect(page.locator('#confirm-modal')).toHaveClass(/open/);
    await expect(page.locator('#confirm-title')).toContainText('Delete file');
    await page.locator('#confirm-cancel').click();
    await expect(page.locator('#confirm-modal')).not.toHaveClass(/open/);
  });

  test('delete file removes from list', async ({ page }) => {
    await login(page);
    const filename = `delete_confirm_${Date.now()}.txt`;
    await uploadDummyFile(page, filename, 'delete confirm');

    await expect(page.locator(`.file-card:has-text("${filename}")`)).toBeVisible({ timeout: 5000 });

    const deleteBtn = page.locator(`.file-card:has-text("${filename}") .btn-icon.danger[data-tooltip="Delete"]`);
    await deleteBtn.click();
    await expect(page.locator('#confirm-modal')).toHaveClass(/open/);
    await page.locator('#confirm-ok').click();

    await page.waitForTimeout(1000);
    await expect(page.locator(`.file-card:has-text("${filename}")`)).toHaveCount(0, { timeout: 5000 });
  });

});

test.describe('Team UI', () => {

  test('create team via UI', async ({ page }) => {
    await login(page);
    await page.click('text=Teams');
    await expect(page.locator('#section-teams')).toBeVisible();

    await page.click('text=New Team');
    await expect(page.locator('#team-modal')).toHaveClass(/open/);

    const teamName = `team_${Date.now()}`;
    await page.fill('#new-team-name', teamName);
    await page.fill('#new-team-desc', 'E2E test team');

    await page.click('#team-modal .btn-primary');
    await page.waitForTimeout(1000);
    await expect(page.locator('#teams-grid')).toContainText(teamName, { timeout: 5000 });
  });

  test('team view shows files tab', async ({ page }) => {
    await login(page);
    await page.click('text=Teams');

    const existingTeam = page.locator('button:has-text("Open")').first();
    if (!(await existingTeam.isVisible().catch(() => false))) {
      await page.click('text=New Team');
      await page.fill('#new-team-name', `view_${Date.now()}`);
      await page.fill('#new-team-desc', 'test');
      await page.click('#team-modal .btn-primary');
      await page.waitForTimeout(1000);
    }

    const openBtn = page.locator('button:has-text("Open")').first();
    await expect(openBtn).toBeVisible({ timeout: 5000 });
    await openBtn.click();

    await expect(page.locator('#section-team-view')).toBeVisible();
    await expect(page.locator('#team-tab-files')).toHaveClass(/active/);
    await expect(page.locator('#team-view-files')).toBeVisible();
  });

});

test.describe('Upload Progress', () => {

  test('progress bar appears during upload', async ({ page }) => {
    await login(page);
    await page.click('text=Upload');

    await page.locator('#file-input').setInputFiles({
      name: `progress_test_${Date.now()}.txt`,
      mimeType: 'text/plain',
      buffer: Buffer.from('progress test'),
    });

    await expect(page.locator('#upload-progress-container')).not.toBeVisible();
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#upload-progress-container')).toBeVisible({ timeout: 3000 });
    await expect(page.locator('#upload-progress-label')).toContainText('Uploading');
    await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 10000 });
  });

});

test.describe('Confirm Modal', () => {

  test('confirm modal can be cancelled', async ({ page }) => {
    await login(page);
    const filename = `modal_test_${Date.now()}.txt`;
    await uploadDummyFile(page, filename, 'modal test');

    const deleteBtn = page.locator(`.file-card:has-text("${filename}") .btn-icon.danger[data-tooltip="Delete"]`);
    await deleteBtn.click();
    await expect(page.locator('#confirm-modal')).toHaveClass(/open/);

    await page.locator('#confirm-cancel').click();
    await expect(page.locator('#confirm-modal')).not.toHaveClass(/open/);
    await expect(page.locator(`.file-card:has-text("${filename}")`)).toBeVisible({ timeout: 3000 });
  });

});
