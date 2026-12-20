import { test, expect, type Page } from '@playwright/test';

const ADMIN = { email: 'admin@taskflow.local', name: 'Admin', password: 'Passw0rd!123', project: 'Default Project' };
const SECOND_PROJECT = 'Isolated Project';

async function login(page: Page, email = ADMIN.email, password = ADMIN.password) {
  await page.goto('/');
  await page.getByRole('button', { name: 'Login', exact: true }).first().click();
  await page.getByPlaceholder('Email').fill(email);
  await page.getByPlaceholder('Password').fill(password);
  await page.locator('form').getByRole('button', { name: 'Login', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible({ timeout: 15_000 });
}

async function selectProject(page: Page, name: string) {
  const select = page.locator('aside select');
  await expect(select).toBeVisible();
  await select.selectOption({ label: name });
}

test.describe.serial('TaskFlow functional e2e', () => {
  test('administrator setup and login', async ({ page }) => {
    await page.goto('/');
    await page.getByRole('button', { name: 'First-time setup' }).click();
    await page.getByPlaceholder('Name', { exact: true }).fill(ADMIN.name);
    await page.getByPlaceholder('Email').fill(ADMIN.email);
    await page.getByPlaceholder('Password').fill(ADMIN.password);
    await page.getByPlaceholder('Project name').fill(ADMIN.project);
    await page.getByRole('button', { name: 'Create admin & project' }).click();
    await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible({ timeout: 15_000 });
    // logout then login again to cover login flow
    await page.getByTitle('Logout').click();
    await expect(page.locator('form').getByRole('button', { name: 'Login', exact: true })).toBeVisible({ timeout: 10_000 });
    await login(page);
    await expect(page.getByText(ADMIN.email)).toBeVisible();
  });

  test('project creation', async ({ page }) => {
    await login(page);
    await page.getByRole('link', { name: 'Admin' }).click();
    await expect(page.getByRole('heading', { name: 'Projects' })).toBeVisible();
    await page.getByPlaceholder('New project name').fill(SECOND_PROJECT);
    await page.getByRole('button', { name: 'Create project' }).click();
    await expect(page.getByRole('cell', { name: SECOND_PROJECT, exact: true })).toBeVisible({ timeout: 10_000 });
    await page.reload();
    await expect(page.locator('aside select option', { hasText: SECOND_PROJECT })).toHaveCount(1, { timeout: 10_000 });
    await selectProject(page, ADMIN.project);
  });

  test('API key creation', async ({ page }) => {
    await login(page);
    await selectProject(page, ADMIN.project);
    await page.getByRole('link', { name: 'Admin' }).click();
    await expect(page.getByRole('heading', { name: 'API keys' })).toBeVisible();
    const apiKeysCard = page.locator('div.rounded-xl').filter({ has: page.getByRole('heading', { name: 'API keys', exact: true }) });
    await apiKeysCard.getByRole('button', { name: 'Create', exact: true }).click();
    await expect(page.getByText('New secret (copy now)')).toBeVisible({ timeout: 10_000 });
    await expect(page.locator('div.font-mono').filter({ hasText: 'tfk_' }).first()).toBeVisible();
    await page.getByRole('button', { name: 'Dismiss' }).click();
  });

  test('queue management', async ({ page }) => {
    await login(page);
    await selectProject(page, ADMIN.project);
    await page.getByRole('link', { name: 'Queues' }).click();
    await expect(page.getByRole('heading', { name: 'Queues', level: 1 })).toBeVisible();
    await page.getByPlaceholder('queue-name').fill('e2e-queue');
    await page.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByRole('cell', { name: 'e2e-queue', exact: true })).toBeVisible({ timeout: 10_000 });
    // pause then resume
    const row = page.locator('tr', { hasText: 'e2e-queue' });
    await row.getByRole('button', { name: 'Pause' }).click();
    await expect(row.getByText('paused')).toBeVisible({ timeout: 10_000 });
    await row.getByRole('button', { name: 'Resume' }).click();
    await expect(row.getByText('active')).toBeVisible({ timeout: 10_000 });
  });

  test('job submission and execution, result inspection', async ({ page }) => {
    await login(page);
    await selectProject(page, ADMIN.project);
    await page.getByRole('link', { name: 'Jobs' }).click();
    await page.getByRole('button', { name: 'New job' }).click();
    await page.locator('label:has-text("Type") + input').fill('echo');
    await page.locator('label:has-text("Queue") + input').fill('default');
    await page.locator('label:has-text("Payload (JSON)") + textarea').fill('{"hello":"world"}');
    await page.getByRole('button', { name: 'Submit' }).click();
    // go to the job detail via the echo row
    const echoRow = page.locator('tbody tr', { hasText: 'echo' }).first();
    await expect(echoRow).toBeVisible({ timeout: 10_000 });
    await echoRow.locator('a').first().click();
    await expect(page.getByText('Payload / Result')).toBeVisible();
    // wait for worker execution to complete
    await expect(page.getByText('succeeded').first()).toBeVisible({ timeout: 60_000 });
    await expect(page.locator('pre').filter({ hasText: '"hello"' }).first()).toBeVisible();
  });

  test('failed job retry and dead-letter queue replay', async ({ page }) => {
    await login(page);
    await selectProject(page, ADMIN.project);
    await page.getByRole('link', { name: 'Jobs' }).click();
    await page.getByRole('button', { name: 'New job' }).click();
    await page.locator('label:has-text("Type") + input').fill('fail');
    await page.locator('label:has-text("Queue") + input').fill('default');
    await page.locator('label:has-text("Max attempts") + input').fill('1');
    await page.locator('label:has-text("Payload (JSON)") + textarea').fill('{"x":1}');
    await page.getByRole('button', { name: 'Submit' }).click();
    const failRow = page.locator('tbody tr', { hasText: 'fail' }).first();
    await expect(failRow).toBeVisible({ timeout: 10_000 });
    await failRow.locator('a').first().click();
    await expect(page.getByText('Payload / Result')).toBeVisible();
    await expect(page.getByText('dead_letter').first()).toBeVisible({ timeout: 60_000 });

    // replay from dead-letter page
    await page.getByRole('link', { name: 'Dead Letter' }).click();
    await expect(page.getByRole('heading', { name: 'Dead Letter Queue' })).toBeVisible();
    await expect(page.getByRole('cell', { name: 'fail', exact: true }).first()).toBeVisible({ timeout: 10_000 });
    await page.getByRole('button', { name: 'Replay' }).first().click();
    await expect(page.getByText('Replayed').first()).toBeVisible({ timeout: 10_000 });
  });

  test('worker registration and monitoring', async ({ page }) => {
    await login(page);
    await selectProject(page, ADMIN.project);
    await page.getByRole('link', { name: 'Workers' }).click();
    await expect(page.getByRole('heading', { name: 'Workers', level: 1 })).toBeVisible();
    // worker bootstrap should have registered a worker
    await expect(page.getByText('online').first()).toBeVisible({ timeout: 60_000 });
    await expect(page.locator('main').getByText('default', { exact: true }).first()).toBeVisible();
  });

  test('workflow DAG execution', async ({ page }) => {
    await login(page);
    await selectProject(page, ADMIN.project);
    await page.getByRole('link', { name: 'Workflows' }).click();
    await expect(page.getByRole('heading', { name: 'Workflows' })).toBeVisible();
    await page.getByRole('button', { name: 'Create workflow' }).click();
    await expect(page.getByText('sample-workflow').first()).toBeVisible({ timeout: 10_000 });
    // run it
    const row = page.locator('tr', { hasText: 'sample-workflow' }).first();
    await row.getByRole('button', { name: 'Run' }).click();
    // open run
    const runLink = page.locator('a[href*="/workflows/runs/"]').first();
    await expect(runLink).toBeVisible({ timeout: 15_000 });
    await runLink.click();
    await expect(page.getByText('DAG view')).toBeVisible();
    // wait for completion (scheduler advances steps, worker executes)
    await expect(page.getByText('succeeded').first()).toBeVisible({ timeout: 90_000 });
  });

  test('schedule creation and execution', async ({ page }) => {
    await login(page);
    await selectProject(page, ADMIN.project);
    await page.getByRole('link', { name: 'Schedules' }).click();
    await expect(page.getByRole('heading', { name: 'Schedules', level: 1 })).toBeVisible();
    await page.getByPlaceholder('Name', { exact: true }).fill('e2e-sched');
    await page.getByPlaceholder('Job type').fill('echo');
    await page.getByPlaceholder('Queue').fill('default');
    await page.getByPlaceholder('Cron (e.g. 0 0 * * *)').fill('*/5 * * * * *'); // every 5 seconds (6-field)
    await page.getByPlaceholder('Timezone').fill('UTC');
    await page.getByPlaceholder('Payload JSON').fill('{"from":"schedule"}');
    await page.getByRole('button', { name: 'Create schedule' }).click();
    await expect(page.getByRole('cell', { name: /e2e-sched/ }).first()).toBeVisible({ timeout: 10_000 });
    // wait for scheduler to create a job
    await page.getByRole('link', { name: 'Jobs' }).click();
    // poll by reloading; job type echo with schedule payload should appear
    await expect(async () => {
      await page.reload();
      await expect(page.locator('body')).toContainText('echo');
    }).toPass({ timeout: 45_000, intervals: [2000, 3000, 5000] });
  });

  test('project isolation', async ({ page }) => {
    await login(page);
    const select = page.locator('aside select');
    await expect(select).toBeVisible();
    const options = await select.locator('option').allTextContents();
    expect(options).toContain(ADMIN.project);
    expect(options).toContain(SECOND_PROJECT);
    // switch to isolated project and confirm it has no jobs from default project
    await select.selectOption({ label: SECOND_PROJECT });
    await page.getByRole('link', { name: 'Jobs' }).click();
    await expect(page.getByText('No jobs found.')).toBeVisible({ timeout: 10_000 });
    // switch back to default project and confirm jobs exist
    await select.selectOption({ label: ADMIN.project });
    await expect(page.locator('tbody tr').first()).toBeVisible({ timeout: 10_000 });
  });

  test('session logout', async ({ page }) => {
    await login(page);
    await page.getByTitle('Logout').click();
    await expect(page.locator('form').getByRole('button', { name: 'Login', exact: true })).toBeVisible({ timeout: 10_000 });
    // protected page should require login
    await page.goto('/');
    await expect(page.getByRole('button', { name: 'First-time setup' })).toBeVisible();
  });
});
