import { test, expect } from '@playwright/test';

test('health endpoint responds', async ({ request, baseURL }) => {
  const res = await request.get(`${baseURL}/healthz`);
  expect(res.ok()).toBeTruthy();
  const body = await res.json();
  expect(body.status).toBe('ok');
});

test('dashboard loads', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('body')).toContainText(/TaskFlow|Dashboard|Jobs|Login/i);
});
