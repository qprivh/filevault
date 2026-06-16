import { test, expect, Page } from '@playwright/test';

async function login(page: Page) {
  await page.goto('/');
  await page.fill('#login-email', 'nurly@test.com');
  await page.fill('#login-password', '123456');
  await page.click('button:has-text("Login →")');
  await expect(page.locator('.topbar-logo')).toBeVisible({ timeout: 8000 });
  await page.click('text=My Files');
}

test.describe('File Operations', () => {

  test('files page loads after login', async ({ page }) => {
    await login(page);
    await expect(page.locator('#section-files')).toBeVisible();
    await expect(page.locator('#section-files .page-title')).toContainText('My Files');
  });

  test('upload a file', async ({ page }) => {
    await login(page);
    await page.click('text=Upload');
    await expect(page.locator('#section-upload')).toBeVisible();

    await page.locator('#file-input').setInputFiles({
      name: `playwright_${Date.now()}.txt`,
      mimeType: 'text/plain',
      buffer: Buffer.from('Hello from Playwright E2E test!'),
    });

    // Новый селектор для списка выбранных файлов
    await expect(page.locator('#selected-files-list')).toBeVisible();
    await page.fill('#upload-comment', 'e2e test upload');
    await page.locator('#upload-submit-btn').click();

    // Теперь после загрузки открывается Upload Report модалка
    await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 10000 });
    await expect(page.locator('#history-modal .modal-title')).toContainText('Upload Report');
  });

  test('file appears in list after upload', async ({ page }) => {
    await login(page);
    await expect(page.locator('#section-files')).toBeVisible();
    const cards = page.locator('.file-card');
    await expect(cards.first()).toBeVisible({ timeout: 8000 });
  });

  test('open version history', async ({ page }) => {
    await login(page);
    await expect(page.locator('#section-files')).toBeVisible();
    const historyBtn = page.locator('button:has-text("History")').first();
    await expect(historyBtn).toBeVisible({ timeout: 8000 });
    await historyBtn.click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/);
    await page.click('.modal-close');
    await expect(page.locator('#history-modal')).not.toHaveClass(/open/);
  });

  test('logout works', async ({ page }) => {
    await login(page);
    await page.click('button:has-text("Logout")');
    await expect(page.locator('.auth-logo')).toBeVisible({ timeout: 5000 });
  });

});