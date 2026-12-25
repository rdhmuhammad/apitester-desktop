import { readFileSync } from 'node:fs';
import path from 'node:path';
import { test, expect, type Page } from '@playwright/test';
import { launchApp, type LaunchedApp } from '../fixtures/launchApp.ts';

type SavedItem = {
  id: string;
  name: string;
  item?: SavedItem[];
  request?: {
    method?: string;
    type?: string;
    header?: Array<{ key: string; value: string }>;
    body?: { mode?: string; graphql?: { query?: string; variables?: string } };
  };
};

function readItems(app: LaunchedApp): SavedItem[] {
  const file = path.join(app.projectDir, 'e2e.postman_collection.json');
  return (JSON.parse(readFileSync(file, 'utf8')) as { item: SavedItem[] }).item;
}

const sidebarRow = (window: Page, name: string) =>
  window.locator('aside button').filter({ hasText: name }).first();
const editorTab = (window: Page, name: string) =>
  window.getByRole('tab').filter({ hasText: name }).first();

test.describe('New GraphQL Request and GQL label', () => {
  let app: LaunchedApp;
  let window: LaunchedApp['window'];

  test.beforeAll(async () => {
    app = await launchApp();
    window = app.window;
  });

  test.afterAll(async () => {
    await app?.close();
  });

  test('creates GraphQL requests from the New Tab menu and a folder menu, labelled GQL', async () => {
    test.setTimeout(90000);
    test.info().annotations.push(
      { type: 'component', description: 'pages/editor/index.tsx' },
      { type: 'component', description: 'SidebarLayout.tsx' },
      { type: 'component', description: 'DragNode.tsx' },
    );

    // 1. New Tab > New GraphQL Request: a POST request already in GraphQL mode.
    const newTabBtn = window.locator('button').filter({ hasText: 'New Tab' }).first();
    await expect(newTabBtn).toBeVisible({ timeout: 15000 });
    await newTabBtn.click({ force: true });
    await window.locator('[role="menuitem"]').filter({ hasText: 'New GraphQL Request' }).click({ force: true });

    await expect(editorTab(window, 'New GraphQL Request')).toContainText('GQL', { timeout: 15000 });
    await expect(sidebarRow(window, 'New GraphQL Request')).toContainText('GQL', { timeout: 15000 });
    await expect(window.locator('button[role="combobox"]').filter({ hasText: 'POST' })).toBeVisible();

    await window.getByRole('tab', { name: 'Body', exact: true }).click({ force: true });
    await expect(window.getByTestId('graphql-body-editor')).toBeVisible();
    await expect(window.locator('button[role="combobox"]').filter({ hasText: 'GraphQL' })).toBeVisible();

    const created = readItems(app).find((item) => item.name === 'New GraphQL Request');
    expect(created?.request?.method).toBe('POST');
    expect(created?.request?.type).toBeUndefined();
    expect(created?.request?.body).toMatchObject({ mode: 'graphql', graphql: { query: '', variables: '' } });
    expect(created?.request?.header).toEqual([expect.objectContaining({ key: 'Content-Type', value: 'application/json' })]);

    // 2. Folder context menu > New GraphQL request.
    // The context menu closes on any scroll: bring the row into view first, so
    // the right-click itself does not scroll the sidebar's horizontal scroller.
    await sidebarRow(window, 'Sample Folder').scrollIntoViewIfNeeded();
    await window.waitForTimeout(300);
    await sidebarRow(window, 'Sample Folder').click({ button: 'right' });
    await window.getByRole('button', { name: 'New GraphQL request', exact: true }).click();
    const nameInput = window.locator('aside input[type="text"]').last();
    await expect(nameInput).toHaveValue('New GraphQL Request');
    await nameInput.fill('Folder Subscription');
    await nameInput.press('Enter');
    await expect(editorTab(window, 'Folder Subscription')).toContainText('GQL', { timeout: 15000 });
    await expect(sidebarRow(window, 'Folder Subscription')).toContainText('GQL');
    const folder = readItems(app).find((item) => item.id === 'fold-sample');
    expect(folder?.item?.find((item) => item.name === 'Folder Subscription')?.request?.body?.mode).toBe('graphql');
  });

  test('switching a request to or from GraphQL updates its label; changing the method keeps GQL', async () => {
    test.setTimeout(90000);
    if (!(await sidebarRow(window, 'Create User').isVisible())) {
      await sidebarRow(window, 'Sample Folder').click();
    }
    await sidebarRow(window, 'Create User').click();
    await expect(editorTab(window, 'Create User')).toContainText('POST', { timeout: 15000 });
    await window.getByRole('tab', { name: 'Body', exact: true }).click({ force: true });

    const typeSelect = window.locator('button[role="combobox"]').filter({ hasText: /GraphQL|JSON Payload|Multipart Form/ });
    await typeSelect.click();
    await window.getByRole('option', { name: 'GraphQL' }).click();
    await expect(editorTab(window, 'Create User')).toContainText('GQL', { timeout: 10000 });
    await expect(sidebarRow(window, 'Create User')).toContainText('GQL', { timeout: 10000 });

    // The HTTP method can still change; the label stays GQL.
    await window.locator('button[role="combobox"]').filter({ hasText: 'POST' }).click();
    await window.getByRole('option', { name: 'PUT' }).click();
    await expect(editorTab(window, 'Create User')).toContainText('GQL');
    await expect(window.locator('button[role="combobox"]').filter({ hasText: 'PUT' })).toBeVisible();

    await typeSelect.click();
    await window.getByRole('option', { name: 'JSON Payload' }).click();
    await expect(editorTab(window, 'Create User')).toContainText('PUT', { timeout: 10000 });
    await expect(sidebarRow(window, 'Create User')).toContainText('PUT', { timeout: 10000 });
  });
});
