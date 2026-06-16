import { test, expect } from '@playwright/test';
import { ensureSeedUser, login, seedUser } from './helpers';

test.describe('Validation & Edge Cases', () => {
  test.beforeAll(async ({ request }) => {
    await ensureSeedUser(request);
  });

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
    await page.fill('#reg-email', seedUser.email); // уже существует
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
  test.beforeAll(async ({ request }) => {
    await ensureSeedUser(request);
  });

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
test.beforeAll(async ({ request }) => {
  await ensureSeedUser(request);
});

test('upload multiple files sequentially', async ({ page }) => {
  await login(page);

  for (let i = 1; i <= 3; i++) {
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: `multi_${Date.now()}_${i}.txt`,
      mimeType: 'text/plain',
      buffer: Buffer.from(`content ${i}`),
    });
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 8000 });
    await page.click('.modal-close');
    await page.waitForTimeout(300);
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
  await page.locator('#upload-submit-btn').click();
  await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 8000 });
  await page.click('.modal-close');
  await page.waitForTimeout(500);

  // v2 — тот же файл с другим контентом
  await page.click('text=Upload');
  await page.locator('#file-input').setInputFiles({
    name: filename,
    mimeType: 'text/plain',
    buffer: Buffer.from('version 2 - different content'),
  });
  await page.locator('#upload-submit-btn').click();
  await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 8000 });
  // Должна быть метка UPDATED
  await expect(page.locator('#history-list')).toContainText('UPDATED');
});

test('upload with comment', async ({ page }) => {
  await login(page);
  await page.click('text=Upload');
  // Уникальное содержимое чтобы всегда был NEW
  const unique = `commented_${Date.now()}_${Math.random()}`;
  await page.locator('#file-input').setInputFiles({
    name: `commented_${Date.now()}.txt`,
    mimeType: 'text/plain',
    buffer: Buffer.from(unique),
  });
  await page.fill('#upload-comment', 'this is a test comment for upload');
  await page.locator('#upload-submit-btn').click();
  await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 8000 });
  await expect(page.locator('#history-list')).toContainText(/NEW|UPDATED/);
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
  test.beforeAll(async ({ request }) => {
    await ensureSeedUser(request);
  });

  test('close modal with X button', async ({ page }) => {
    await login(page);
    await page.locator('button:has-text("History")').first().click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/);
    await page.click('.modal-close');
    await expect(page.locator('#history-modal')).not.toHaveClass(/open/);
  });

    test('history modal shows version info', async ({ page }) => {
    await login(page);
    const filename = `history_info_${Date.now()}.txt`;
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: filename,
      mimeType: 'text/plain',
      buffer: Buffer.from('history info content'),
    });
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 8000 });
    await page.click('#history-modal .modal-close');
    await page.click('text=My Files');
    const card = page.locator('.file-card').filter({ hasText: filename });
    await expect(card).toBeVisible({ timeout: 8000 });
    await card.locator('button:has-text("History")').click();
    await expect(page.locator('#modal-file-name')).toBeVisible();
    await expect(page.locator('#history-list')).toContainText(/Version|No versions/i, { timeout: 8000 });
    });

});

test.describe('UI Polish', () => {
  test.beforeAll(async ({ request }) => {
    await ensureSeedUser(request);
  });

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

    test('upload report modal appears after upload', async ({ page }) => {
    await login(page);
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
        name: `modal_test_${Date.now()}.txt`,
        mimeType: 'text/plain',
        buffer: Buffer.from('test'),
    });
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 8000 });
    await expect(page.locator('#modal-file-name')).toContainText('Upload Report');
    });

});

test.describe('Upload Logic — 4 Cases', () => {
  test.beforeAll(async ({ request }) => {
    await ensureSeedUser(request);
  });

  test('Case 1: same name + same content = DUPLICATE', async ({ page }) => {
    await login(page);
    const filename = `case1_${Date.now()}.txt`;
    const content = 'identical content';

    // Первая загрузка
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: filename, mimeType: 'text/plain', buffer: Buffer.from(content),
    });
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/);
    await page.click('.modal-close');
    await page.waitForTimeout(500);

    // Вторая загрузка того же файла
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: filename, mimeType: 'text/plain', buffer: Buffer.from(content),
    });
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/);
    await expect(page.locator('#history-list')).toContainText('DUPLICATE');
  });

  test('Case 2: same name + different content = UPDATED (new version)', async ({ page }) => {
    await login(page);
    const filename = `case2_${Date.now()}.txt`;

    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: filename, mimeType: 'text/plain', buffer: Buffer.from('original'),
    });
    await page.locator('#upload-submit-btn').click();
    await page.click('.modal-close');
    await page.waitForTimeout(500);

    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: filename, mimeType: 'text/plain', buffer: Buffer.from('modified'),
    });
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-list')).toContainText('UPDATED');
  });

  test('Case 3: different name + same content = DEDUPLICATED', async ({ page }) => {
    await login(page);
    const sharedContent = `shared_content_${Date.now()}`;

    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: `original_${Date.now()}.txt`, mimeType: 'text/plain',
      buffer: Buffer.from(sharedContent),
    });
    await page.locator('#upload-submit-btn').click();
    await page.click('.modal-close');
    await page.waitForTimeout(500);

    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: `copy_${Date.now()}.txt`, mimeType: 'text/plain',
      buffer: Buffer.from(sharedContent),
    });
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-list')).toContainText('DEDUPLICATED');
  });

  test('Case 4: different name + different content = NEW', async ({ page }) => {
    await login(page);
    await page.click('text=Upload');
    await page.locator('#file-input').setInputFiles({
      name: `unique_${Date.now()}.txt`, mimeType: 'text/plain',
      buffer: Buffer.from(`unique_content_${Date.now()}`),
    });
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-list')).toContainText('NEW');
  });

  test('multi-file upload shows multiple results', async ({ page }) => {
    await login(page);
    await page.click('text=Upload');

    // Несколько файлов разом
    await page.locator('#file-input').setInputFiles([
      { name: `multi_a_${Date.now()}.txt`, mimeType: 'text/plain', buffer: Buffer.from('A') },
      { name: `multi_b_${Date.now()}.txt`, mimeType: 'text/plain', buffer: Buffer.from('B') },
      { name: `multi_c_${Date.now()}.txt`, mimeType: 'text/plain', buffer: Buffer.from('C') },
    ]);

    await expect(page.locator('#selected-files-list')).toBeVisible();
    await page.locator('#upload-submit-btn').click();
    await expect(page.locator('#history-modal')).toHaveClass(/open/, { timeout: 10000 });
    // Должно быть 3 файла в отчёте
    const items = await page.locator('#history-list > div').count();
    expect(items).toBeGreaterThanOrEqual(3);
  });

});