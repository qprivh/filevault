import { test, expect } from '@playwright/test';
import { ensureSeedUser, seedUser } from './helpers';

test.describe('Auth Flow', () => {
  test.beforeAll(async ({ request }) => {
    await ensureSeedUser(request);
  });

  test('login page loads', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('.auth-logo')).toBeVisible();
    await expect(page.locator('#login-email')).toBeVisible();
    await expect(page.locator('#login-password')).toBeVisible();
  });

  test('register new user', async ({ page }) => {
    await page.goto('/');
    const ts = Date.now();
    await page.click('button:has-text("Register")');
    await page.fill('#reg-username', `user_${ts}`);
    await page.fill('#reg-email', `e2e_${ts}@test.com`);
    await page.fill('#reg-password', 'password123');
    // Кликаем именно кнопку сабмита
    await page.click('button:has-text("Create account")');
    await expect(page.locator('.toast')).toContainText('Account created', { timeout: 5000 });
  });

  test('login with valid credentials', async ({ page }) => {
    await page.goto('/');
    await page.fill('#login-email', seedUser.email);
    await page.fill('#login-password', seedUser.password);
    // Используем точный текст с →
    await page.click('button:has-text("Login →")');
    await expect(page.locator('.topbar-logo')).toBeVisible({ timeout: 8000 });
    await expect(page.locator('#user-email-display')).toContainText(seedUser.email);
  });

  test('show error for wrong password', async ({ page }) => {
    await page.goto('/');
    await page.fill('#login-email', seedUser.email);
    await page.fill('#login-password', 'wrongpass');
    await page.click('button:has-text("Login →")');
    await expect(page.locator('#login-error')).toBeVisible({ timeout: 5000 });
  });

});