import { APIRequestContext, expect, Page } from '@playwright/test';

export const seedUser = {
  username: `nurly_${process.pid}_${Date.now()}`,
  email: `nurly_${process.pid}_${Date.now()}@test.com`,
  password: '123456',
};

export async function ensureSeedUser(request: APIRequestContext) {
  const response = await request.post('http://localhost:8080/api/v1/auth/register', {
    data: {
      username: seedUser.username,
      email: seedUser.email,
      password: seedUser.password,
    },
  });

  // 201 = created, 409 = already exists from previous test run.
  if (![201, 409].includes(response.status())) {
    throw new Error(`failed to prepare seed user: HTTP ${response.status()} ${await response.text()}`);
  }
}

export async function login(page: Page) {
  await page.goto('/');
  if (await page.locator('.topbar-logo').isVisible().catch(() => false)) {
    return;
  }
  await expect(page.locator('#login-email')).toBeVisible({ timeout: 8000 });
  await page.fill('#login-email', seedUser.email);
  await page.fill('#login-password', seedUser.password);
  await page.locator('#login-form .btn-primary').click();
  await expect(page.locator('.topbar-logo')).toBeVisible({ timeout: 8000 });
}
