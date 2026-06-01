import { test, expect, Page } from '@playwright/test';

async function login(page: Page) {
  await page.goto('/');
  await page.fill('#login-email', 'nurly@test.com');
  await page.fill('#login-password', '123456');
  await page.click('button:has-text("Login →")');
  await expect(page.locator('.topbar-logo')).toBeVisible({ timeout: 8000 });
}

test.describe('Validation & Edge Cases', () => {

  test('register with empty fields shows error', async ({ page }) => {
    await page.goto('/');
    await page.click('button:has-text("Register")');
    await page.click('button:has-text("Create account")');
    // Браузер не отправляет — поле не заполнено или показывается ошибка
    await expect(page.locator('#app-page')).toBeHidden();
  });

  test('register with duplicate email shows error', async ({ page }) => {
    await page.goto('/');
    await page.click('button:has-text("Register")');
    await page.fill('#reg-username', 'dup' + Date.now());
    await page.fill('#reg-email', 'nurly@test.com'); // уже существует
    await page.fill('#reg-password', 'password123');
    await page.click('button:has-text("Create account")');
    await expect(page.locator('#reg-error')).toBeVisible({ timeout: 5000 });
  });

  test('login with non-existent email shows error', async ({ page }) => {
    await page.goto('/');
    await page.fill('#login-email', 'nobody@nowhere.com');
    await page.fill('#login-password', 'somepass');
    await page.click('button:has-text("Login →")');
    await expect(page.locator('#login-error')).toBeVisible({ timeout: 5000 });
  });

  test('token persists across page reload', async ({ page }) => {
    await login(page);
    await page.reload();
    await expect(page.locator('.topbar-logo')).toBeVisible({ timeout: 5000 });
    await expect(page.locator('.auth-logo')).toBeHidden();
  });

  test('switch between login and register tabs', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#login-form')).toBeVisible();

    await page.click('button:has-text("Register")');
    await expect(page.locator('#register-form')).toBeVisible();
    await expect(page.locator('#login-form')).toBeHidden();

    await page.click('button:has-text("Login")').catch(() => {});
    // Кликаем именно таб
    await page.locator('.tab-btn:has-text("Login")').click();
    await expect(page.locator('#login-form')).toBeVisible();
  });

});

test.describe('Navigation', () => {

  test('switch between Files and Upload sections', async ({ page }) => {
    await login(page);
    await expect(page.locator('#section-files')).toBeVisible();
    await expect(page.locator('#section-upload')).toBeHidden();

    await page.click('text=Upload');
    await expect(page.locator('#section-upload')).toBeVisible();
    await expect(page.locator('#section-files')).toBeHidden();

    await page.click('text=My Files');
    await expect(page.locator('#section-files')).toBeVisible();
  });

  test('sidebar shows active state', async ({ page }) => {
    await login(page);
    const filesItem = page.locator('.sidebar-item').filter({ hasText: 'My Files' });
    await expect(filesItem).toHaveClass(/active/);

    await page.click('text=Upload');
    const uploadItem = page.locator('.sidebar-item').filter({ hasText: 'Upload' });
    await expect(uploadItem).toHaveClass(/active/);
  });

});

test.describe('File Operations Extended', () => {

  test('upload multiple files sequentially', async ({ page }) => {
    await login(page);

    for (let i = 1; i <= 3; i++) {
      await page.click('text=Upload');
      await page.locator('#file-input').setInputFiles({
        name: `multi_${Date.now()}_${i}.txt`,
        mimeType: 'text/plain',
        buffer: Buffer.from(`content ${i}`),
      });
      await page.click('button:has-text("Upload →")');
      await expect(page.locator('.toast')).toContainText('uploaded successfully', { timeout: 5000 });
      await page.waitForTimeout(500);
    }
  });

  test('upload same file creates new version', async ({ page }) => {
    await login(page);
    const filename = `versioned_${Date.now()}.txt`;

    // v1
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: filename,
      mimeType: 'text/plain',
      buffer: Buffer.from('version 1'),
    });
    await page.click('button:has-text("Upload →")');
    await expect(page.locator('.toast')).toContainText('uploaded', { timeout: 5000 });
    await page.waitForTimeout(800);

    // v2
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: filename,
      mimeType: 'text/plain',
      buffer: Buffer.from('version 2'),
    });
    await page.click('button:has-text("Upload →")');
    await expect(page.locator('.toast')).toContainText('uploaded', { timeout: 5000 });
  });

  test('upload with comment', async ({ page }) => {
    await login(page);
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: `commented_${Date.now()}.txt`,
      mimeType: 'text/plain',
      buffer: Buffer.from('test content'),
    });
    await page.fill('#upload-comment', 'this is a test comment for upload');
    await page.click('button:has-text("Upload →")');
    await expect(page.locator('.toast')).toContainText('uploaded successfully', { timeout: 5000 });
  });

  test('file card shows version badge', async ({ page }) => {
    await login(page);
    await expect(page.locator('.file-version').first()).toBeVisible({ timeout: 5000 });
    const text = await page.locator('.file-version').first().textContent();
    expect(text).toMatch(/v\d+/);
  });

  test('file card shows file icon', async ({ page }) => {
    await login(page);
    await expect(page.locator('.file-icon').first()).toBeVisible({ timeout: 5000 });
  });

});

test.describe('History Modal', () => {

  test('close modal with X button', async ({ page }) => {
    await login(page);
    await page.locator('button:has-text("History")').first().click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/);
    await page.click('.modal-close');
    await expect(page.locator('#history-modal')).not.toHaveClass(/open/);
  });

  test('history modal shows version info', async ({ page }) => {
    await login(page);
    await page.locator('button:has-text("History")').first().click();
    await expect(page.locator('.modal-title')).toBeVisible();
    // Должна быть хотя бы одна версия или сообщение "no versions"
    const hasVersions = await page.locator('.version-item').count();
    const hasEmpty = await page.locator('text=No versions').count();
    expect(hasVersions + hasEmpty).toBeGreaterThan(0);
  });

});

test.describe('UI Polish', () => {

  test('logo is visible everywhere', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('.auth-logo')).toBeVisible();
    await login(page);
    await expect(page.locator('.topbar-logo')).toBeVisible();
  });

  test('user email is displayed after login', async ({ page }) => {
    await login(page);
    await expect(page.locator('#user-email-display')).toContainText('@');
  });

  test('toast disappears after few seconds', async ({ page }) => {
    await login(page);
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: `toast_${Date.now()}.txt`,
      mimeType: 'text/plain',
      buffer: Buffer.from('test'),
    });
    await page.click('button:has-text("Upload →")');
    await expect(page.locator('.toast')).toHaveClass(/show/);
    await page.waitForTimeout(4000);
    await expect(page.locator('.toast')).not.toHaveClass(/show/);
  });

});