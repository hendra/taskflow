import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: './e2e',
  timeout: 120_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL: process.env.TASKFLOW_E2E_BASE_URL || 'http://localhost:8080',
    headless: true,
  },
  reporter: [['list']],
});
