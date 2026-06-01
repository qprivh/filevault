import { test, expect, Page } from '@playwright/test';

async function login(page: Page) {
  await page.goto('/');
  await page.fill('#login-email', 'nurly@test.com');
  await page.fill('#login-password', '123456');
  await page.click('button:has-text("Login →")');
  await expect(page.locator('.topbar-logo')).toBeVisible({ timeout: 8000 });
  // Гарантируем что мы на странице файлов
  await page.click('text=My Files');
}

test.describe('File Operations', () => {

  test('files page loads after login', async ({ page }) => {
    await login(page);
    await expect(page.locator('#section-files')).toBeVisible();
    // Используем уникальный селектор внутри секции
    await expect(page.locator('#section-files .page-title')).toContainText('My Files');
  });

  test('upload a file', async ({ page }) => {
    await login(page);
    await page.click('text=Upload');
    await expect(page.locator('#section-upload')).toBeVisible();

    await page.locator('#file-input').setInputFiles({
      name: 'playwright_test.txt',
      mimeType: 'text/plain',
      buffer: Buffer.from('Hello from Playwright E2E test!'),
    });

    await expect(page.locator('#selected-file')).toBeVisible();
    await page.fill('#upload-comment', 'e2e test upload');
    await page.click('button:has-text("Upload →")');
    await expect(page.locator('.toast')).toContainText('uploaded successfully', { timeout: 8000 });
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
    await expect(page.locator('.modal-title')).toBeVisible();
    await page.click('.modal-close');
    await expect(page.locator('#history-modal')).not.toHaveClass(/open/);
  });

  test('logout works', async ({ page }) => {
    await login(page);
    await page.click('button:has-text("Logout")');
    await expect(page.locator('.auth-logo')).toBeVisible({ timeout: 5000 });
  });

});