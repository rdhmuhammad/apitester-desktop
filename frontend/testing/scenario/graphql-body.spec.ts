import { readFileSync } from 'node:fs';
import path from 'node:path';
import { test, expect, type Page } from '@playwright/test';
import { launchApp, startLocalHttpServer, type LaunchedApp, type LocalHttpServer } from '../fixtures/launchApp.ts';

const GQL_REQUEST_ID = 'req-gql-users';

const graphqlItem = {
  id: GQL_REQUEST_ID,
  funIden: GQL_REQUEST_ID,
  name: 'GraphQL Users',
  request: {
    funIden: GQL_REQUEST_ID,
    method: 'POST',
    header: [{ id: 'h-ct', key: 'Content-Type', value: 'application/json' }],
    url: { raw: '/graphql', host: [], path: ['graphql'] },
    body: {
      mode: 'graphql',
      graphql: {
        query: 'query User($id: ID!) { user(id: $id) { name } }',
        variables: '{"id": "{{userId}}"}',
      },
    },
  },
  response: [],
};

type SavedBody = { mode?: string; raw?: string; graphql?: { query?: string; variables?: string } };

function readSavedBody(app: LaunchedApp): SavedBody | undefined {
  const file = path.join(app.projectDir, 'e2e.postman_collection.json');
  const docs = JSON.parse(readFileSync(file, 'utf8')) as { item: Array<{ id: string; request?: { body?: SavedBody } }> };
  return docs.item.find((item) => item.id === GQL_REQUEST_ID)?.request?.body;
}

async function replaceEditorText(window: Page, testId: string, text: string) {
  const content = window.getByTestId(testId).locator('.cm-content');
  await content.click();
  await window.keyboard.press('ControlOrMeta+A');
  await window.keyboard.press('Delete');
  // insertText bypasses auto-closing brackets, so the text lands as written.
  await window.keyboard.insertText(text);
}

async function openGraphQLRequest(window: Page) {
  await window.getByText('GraphQL Users', { exact: true }).first().click({ force: true });
  const bodyTab = window.getByRole('tab', { name: 'Body', exact: true });
  await expect(bodyTab).toBeVisible({ timeout: 15000 });
  await bodyTab.click({ force: true });
}

test.describe('GraphQL body editor', () => {
  let app: LaunchedApp;
  let window: LaunchedApp['window'];
  let server: LocalHttpServer;

  test.beforeAll(async () => {
    server = await startLocalHttpServer((req, res) => {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ data: { me: { id: '1' } }, echo: req.body }));
    });
    app = await launchApp({ baseUrl: server.baseUrl, extraItems: [graphqlItem] });
    window = app.window;
  });

  test.afterAll(async () => {
    await app?.close();
    await server?.close();
  });

  test('opens an imported GraphQL request, saves edits as GraphQL, and sends query + variables', async () => {
    test.setTimeout(90000);
    test.info().annotations.push(
      { type: 'component', description: 'RequestConfig/index.tsx' },
      { type: 'component', description: 'BodyEditor.tsx' },
      { type: 'component', description: 'GraphQLBodyEditor.tsx' },
    );

    await openGraphQLRequest(window);

    // 1. The imported query and variables are visible, in GraphQL mode.
    const typeSelect = window.locator('button[role="combobox"]').filter({ hasText: /GraphQL|JSON Payload|Multipart Form/ });
    await expect(typeSelect).toHaveText(/GraphQL/, { timeout: 15000 });
    await expect(window.getByTestId('graphql-query-editor')).toContainText('query User($id: ID!)');
    await expect(window.getByTestId('graphql-variables-editor')).toContainText('{{userId}}');

    // 2. Editing the query and variables saves GraphQL mode, never raw.
    await replaceEditorText(window, 'graphql-query-editor', 'query Me($id: ID) { me(id: $id) { id } }');
    await replaceEditorText(window, 'graphql-variables-editor', '{"id": "{{userId}}", "limit": 5}');
    await expect
      .poll(() => {
        const body = readSavedBody(app);
        return `${body?.mode}|${body?.graphql?.query}|${body?.graphql?.variables}`;
      }, { timeout: 10000 })
      .toBe('graphql|query Me($id: ID) { me(id: $id) { id } }|{"id": "{{userId}}", "limit": 5}');

    // 3. Reload shows the same content.
    await window.reload();
    await window.waitForLoadState('domcontentloaded');
    await openGraphQLRequest(window);
    await expect(window.getByTestId('graphql-query-editor')).toContainText('query Me($id: ID)', { timeout: 15000 });

    // 4. Send delivers {"query","variables"} with {{vars}} resolved.
    const sendBtn = window.getByRole('button', { name: /Send Request/i });
    await expect(sendBtn).toBeEnabled();
    await sendBtn.click();
    // Opening the request also fetches its schema: count only real sends.
    const sends = () => server.requests.filter((req) => !req.body.includes('"operationName":"IntrospectionQuery"'));
    await expect.poll(() => sends().length, { timeout: 15000 }).toBe(1);
    const sent = sends()[0];
    expect(sent.method).toBe('POST');
    expect(sent.url).toBe('/graphql');
    expect(String(sent.headers['content-type'])).toContain('application/json');
    expect(JSON.parse(sent.body)).toEqual({
      query: 'query Me($id: ID) { me(id: $id) { id } }',
      variables: { id: 'testing', limit: 5 },
    });

    // 5. Switching to JSON and back keeps the GraphQL content (as in Postman).
    await typeSelect.click();
    await window.getByRole('option', { name: 'JSON Payload' }).click();
    await expect.poll(() => readSavedBody(app)?.mode, { timeout: 10000 }).toBe('raw');
    expect(readSavedBody(app)?.graphql?.query).toBe('query Me($id: ID) { me(id: $id) { id } }');
    await typeSelect.click();
    await window.getByRole('option', { name: 'GraphQL' }).click();
    await expect.poll(() => readSavedBody(app)?.mode, { timeout: 10000 }).toBe('graphql');
    await expect(window.getByTestId('graphql-query-editor')).toContainText('query Me($id: ID)');
  });

  test('warns about invalid variables JSON (not about placeholders) and still allows sending', async () => {
    test.setTimeout(60000);
    await openGraphQLRequest(window);
    // An unquoted placeholder becomes valid JSON once resolved: no warning.
    await replaceEditorText(window, 'graphql-variables-editor', '{"limit": {{pageSize}}}');
    await window.waitForTimeout(700);
    await expect(window.getByText(/Variables are not valid JSON/)).toHaveCount(0);
    await replaceEditorText(window, 'graphql-variables-editor', '{"id": ');
    await expect(window.getByText(/Variables are not valid JSON/)).toBeVisible({ timeout: 10000 });
    const sendBtn = window.getByRole('button', { name: /Send Request/i });
    await expect(sendBtn).toBeEnabled();
  });
});
