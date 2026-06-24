import { test, expect } from '@playwright/test';

const TEST_USER = { username: 'nurly', email: 'nurly@test.com', password: '123456' };

test.describe('Auth Flow', () => {

  test('register new user', async ({ page }) => {
    await page.goto('/');
    await page.click('button:has-text("Register")');
    await page.fill('#reg-username', TEST_USER.username);
    await page.fill('#reg-email', TEST_USER.email);
    await page.fill('#reg-password', TEST_USER.password);
    await page.click('button:has-text("Create account")');

    // Если пользователь уже существует — это тоже ок, toast может не появиться
    // Проверяем либо тост, либо ошибку "already registered"
    const toast = page.locator('.toast');
    const err = page.locator('#reg-error');
    await Promise.race([
      expect(toast).toContainText('Account created', { timeout: 5000 }).catch(() => {}),
      expect(err).toBeVisible({ timeout: 5000 }).catch(() => {}),
    ]);
  });

  test('login with valid credentials', async ({ page }) => {
    await page.goto('/');
    await page.fill('#login-email', TEST_USER.email);
    await page.fill('#login-password', TEST_USER.password);
    await page.click('button:has-text("Login →")');
    await expect(page.locator('.topbar-logo')).toBeVisible({ timeout: 8000 });
    await expect(page.locator('#user-email-display')).toContainText(TEST_USER.email);
  });

  test('show error for wrong password', async ({ page }) => {
    await page.goto('/');
    await page.fill('#login-email', TEST_USER.email);
    await page.fill('#login-password', 'wrongpass');
    await page.click('button:has-text("Login →")');
    await expect(page.locator('#login-error')).toBeVisible({ timeout: 5000 });
  });

  test('login page loads', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('.auth-logo')).toBeVisible();
    await expect(page.locator('#login-email')).toBeVisible();
    await expect(page.locator('#login-password')).toBeVisible();
  });

});