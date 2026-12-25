import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { test, expect, type Page } from '@playwright/test';
import { buildSchema, graphql, type GraphQLSchema } from 'graphql';
import { launchApp, startLocalHttpServer, type LaunchedApp, type LocalHttpServer, type RecordedHttpRequest } from '../fixtures/launchApp.ts';

const SCHEMA_V1 = buildSchema(`
  """The root query"""
  type Query {
    """Find a user by id"""
    user(id: ID!): User
    users: [User!]!
    legacy: String @deprecated(reason: "Use user")
  }
  type Mutation {
    rename(id: ID!, name: String!): User
  }
  """A person"""
  type User {
    id: ID!
    name: String
    email: String
  }
`);

const SCHEMA_V2 = buildSchema(`
  type Query {
    version: String
  }
`);

const rootValue = {
  user: ({ id }: { id: string }) => ({ id, name: 'Ada', email: 'ada@example.com' }),
  users: () => [],
  legacy: () => 'old',
  rename: ({ id, name }: { id: string; name: string }) => ({ id, name, email: null }),
  version: () => '2',
};

function graphqlItem(id: string, name: string, url: string, query: string) {
  return {
    id,
    funIden: id,
    name,
    request: {
      funIden: id,
      method: 'POST',
      header: [{ id: `${id}-ct`, key: 'Content-Type', value: 'application/json' }],
      url: { raw: url, host: [], path: [url.replace(/^\//, '')] },
      body: { mode: 'graphql', graphql: { query, variables: '' } },
    },
    response: [],
  };
}

const SCHEMA_REQUEST_ID = 'req-gql-schema';
const LOCKED_REQUEST_ID = 'req-gql-locked';

const isIntrospection = (req: RecordedHttpRequest) => req.body.includes('"operationName":"IntrospectionQuery"');

type SavedBody = { mode?: string; graphql?: { query?: string; operationName?: string } };

function readSavedBody(app: LaunchedApp, id: string): SavedBody | undefined {
  const file = path.join(app.projectDir, 'e2e.postman_collection.json');
  const docs = JSON.parse(readFileSync(file, 'utf8')) as { item: Array<{ id: string; request?: { body?: SavedBody } }> };
  return docs.item.find((item) => item.id === id)?.request?.body;
}

async function replaceQuery(window: Page, text: string) {
  const content = window.getByTestId('graphql-query-editor').locator('.cm-content');
  await content.click();
  await window.keyboard.press('ControlOrMeta+A');
  await window.keyboard.press('Delete');
  // insertText bypasses auto-closing brackets, so the text lands as written.
  await window.keyboard.insertText(text);
}

/** The screen position of the first whole-word match of `word` in the query editor. */
async function wordPosition(window: Page, word: string): Promise<{ x: number; y: number }> {
  const point = await window.evaluate((target) => {
    const root = document.querySelector('[data-testid="graphql-query-editor"] .cm-content');
    if (!root) return null;
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    const pattern = new RegExp(`\\b${target}\\b`);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const match = pattern.exec(node.textContent ?? '');
      if (!match) continue;
      const range = document.createRange();
      range.setStart(node, match.index);
      range.setEnd(node, match.index + target.length);
      const rect = range.getBoundingClientRect();
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
    }
    return null;
  }, word);
  if (!point) throw new Error(`"${word}" is not in the query editor`);
  return point;
}

async function openRequest(window: Page, name: string) {
  await window.getByText(name, { exact: true }).first().click({ force: true });
  const bodyTab = window.getByRole('tab', { name: 'Body', exact: true });
  await expect(bodyTab).toBeVisible({ timeout: 15000 });
  await bodyTab.click({ force: true });
  await expect(window.getByTestId('graphql-query-editor')).toBeVisible({ timeout: 15000 });
}

test.describe('GraphQL schema-aware editor', () => {
  let app: LaunchedApp;
  let window: LaunchedApp['window'];
  let server: LocalHttpServer;
  let filesDir: string;

  test.beforeAll(async () => {
    filesDir = mkdtempSync(path.join(tmpdir(), 'apitester-gql-schema-'));
    server = await startLocalHttpServer((req, res) => {
      const route = req.url.split('?')[0];
      const schemas: Record<string, GraphQLSchema> = { '/graphql': SCHEMA_V1, '/graphql-v2': SCHEMA_V2, '/locked': SCHEMA_V1 };
      const schema = schemas[route];
      let payload: { query?: string; variables?: Record<string, unknown>; operationName?: string } = {};
      try {
        payload = JSON.parse(req.body || '{}');
      } catch {
        // answered below as a GraphQL error
      }
      const reply = (body: unknown) => {
        res.writeHead(200, { 'Content-Type': 'application/json' });
        res.end(JSON.stringify(body));
      };
      if (!schema) {
        res.writeHead(404, { 'Content-Type': 'text/plain' });
        res.end('not found');
        return;
      }
      if (route === '/locked' && payload.query?.includes('__schema')) {
        reply({ errors: [{ message: 'GraphQL introspection is not allowed' }] });
        return;
      }
      void graphql({
        schema,
        source: payload.query ?? '',
        variableValues: payload.variables,
        operationName: payload.operationName,
        rootValue,
      }).then(reply);
    });
    app = await launchApp({
      baseUrl: server.baseUrl,
      extraItems: [
        graphqlItem(SCHEMA_REQUEST_ID, 'Schema GraphQL', '/graphql', 'query GetUser { user(id: 1) { name } }'),
        graphqlItem(LOCKED_REQUEST_ID, 'Locked GraphQL', '/locked', 'query { user(id: 1) { name } }'),
      ],
    });
    window = app.window;
  });

  test.afterAll(async () => {
    await app?.close();
    await server?.close();
    if (filesDir) rmSync(filesDir, { recursive: true, force: true });
  });

  test('fetches the schema, then autocompletes, validates, shows hover docs, browses Docs and picks the operation', async () => {
    test.setTimeout(120000);
    test.info().annotations.push(
      { type: 'component', description: 'GraphQLBodyEditor.tsx' },
      { type: 'component', description: 'GraphQLSchemaBar.tsx' },
      { type: 'component', description: 'GraphQLDocsPanel.tsx' },
      { type: 'component', description: 'useGraphQLSchema.ts' },
    );

    await openRequest(window, 'Schema GraphQL');

    // 1. Nothing is cached: the schema is fetched automatically, once.
    const status = window.getByTestId('graphql-schema-status');
    await expect(status).toHaveText(/Schema fetched just now/, { timeout: 20000 });
    await expect(status).toHaveAttribute('data-source', 'introspection');
    expect(server.requests.filter(isIntrospection).map((req) => req.url)).toEqual(['/graphql']);
    await expect(window.getByTestId('graphql-schema-notice')).toHaveCount(0);

    // 2. Invalid fields are underlined, deprecated ones warned, {{variables}} left alone.
    await replaceQuery(window, 'query GetUser { user(id: {{userId}}) { name nope } legacy }');
    const editor = window.getByTestId('graphql-query-editor');
    await expect(editor.locator('.cm-lintRange-error')).toHaveCount(1, { timeout: 10000 });
    await expect(editor.locator('.cm-lintRange-error')).toHaveText('nope');
    await expect(editor.locator('.cm-lintRange-warning')).toHaveText('legacy');

    // 3. Hover docs show the field's signature and description.
    const userWord = await wordPosition(window, 'user');
    await window.mouse.move(userWord.x, userWord.y);
    const hover = window.locator('.cm-graphql-hover');
    await expect(hover).toBeVisible({ timeout: 10000 });
    await expect(hover).toContainText('Query.user');
    await expect(hover).toContainText('Find a user by id');
    await window.mouse.move(0, 0);

    // 4. Completion offers the schema's fields, also after a {{variable}}.
    await replaceQuery(window, 'query GetUser { user(id: {{userId}}) { ');
    await window.keyboard.type('em');
    const completions = window.locator('.cm-tooltip-autocomplete');
    await expect(completions).toBeVisible({ timeout: 10000 });
    await expect(completions).toContainText('email');
    // CodeMirror ignores accept keys for 75 ms after the list changes (interactionDelay).
    await window.waitForTimeout(200);
    await window.keyboard.press('Tab');
    await expect(editor).toContainText('{ email');

    // 5. Docs: root types, a type's fields and descriptions, navigation.
    await replaceQuery(window, 'query GetUser { user(id: 1) { name } }');
    await window.getByTestId('graphql-docs-toggle').click();
    const docs = window.getByTestId('graphql-docs-panel');
    await expect(docs).toBeVisible();
    await expect(docs).toContainText('query: Query');
    await expect(docs).toContainText('mutation: Mutation');
    await docs.getByRole('button', { name: 'Query', exact: true }).first().click();
    await expect(window.getByTestId('graphql-docs-title')).toHaveText('Query');
    const userField = docs.locator('[data-field="user"]');
    await expect(userField).toContainText('Find a user by id');
    await userField.getByRole('button', { name: 'User', exact: true }).click();
    await expect(window.getByTestId('graphql-docs-title')).toHaveText('User');
    await expect(docs.locator('[data-field="email"]')).toBeVisible();
    await window.getByTestId('graphql-docs-back').click();
    await expect(window.getByTestId('graphql-docs-title')).toHaveText('Query');
    await window.getByTestId('graphql-docs-close').click();
    await expect(docs).toHaveCount(0);

    // 6. Ctrl/Cmd+click on a field opens it in Docs.
    const clickTarget = await wordPosition(window, 'user');
    await window.keyboard.down('ControlOrMeta');
    await window.mouse.click(clickTarget.x, clickTarget.y);
    await window.keyboard.up('ControlOrMeta');
    await expect(window.getByTestId('graphql-docs-title')).toHaveText('Query', { timeout: 10000 });
    await expect(docs.locator('[data-field="user"]')).toHaveClass(/bg-amber-100/);
    await window.getByTestId('graphql-docs-close').click();

    // 7. Two operations: the first is chosen and saved, the selector switches it, Send uses it.
    await replaceQuery(window, 'query GetUser { user(id: 1) { name } }\nmutation Rename { rename(id: 1, name: "Bob") { name } }');
    const operationSelect = window.getByTestId('graphql-operation-select');
    await expect(operationSelect).toBeVisible({ timeout: 10000 });
    await expect(operationSelect).toHaveText(/GetUser/);
    await expect.poll(() => readSavedBody(app, SCHEMA_REQUEST_ID)?.graphql?.operationName, { timeout: 10000 }).toBe('GetUser');
    await operationSelect.click();
    await window.getByRole('option', { name: /Rename/ }).click();
    await expect(operationSelect).toHaveText(/Rename/);
    await expect.poll(() => readSavedBody(app, SCHEMA_REQUEST_ID)?.graphql?.operationName, { timeout: 10000 }).toBe('Rename');

    const sent = () => server.requests.filter((req) => !isIntrospection(req));
    const before = sent().length;
    await window.getByRole('button', { name: /Send Request/i }).click();
    await expect.poll(() => sent().length, { timeout: 15000 }).toBe(before + 1);
    expect(JSON.parse(sent()[sent().length - 1].body)).toMatchObject({ operationName: 'Rename' });
    await expect(window.getByText('"Bob"').first()).toBeVisible({ timeout: 15000 });

    // 8. Pointing the request at another endpoint fetches that schema (debounced).
    await window.getByRole('textbox', { name: 'Endpoint path' }).fill('/graphql-v2');
    await expect
      .poll(() => server.requests.filter(isIntrospection).map((req) => req.url), { timeout: 15000 })
      .toEqual(['/graphql', '/graphql-v2']);
    await expect(status).toHaveText(/Schema fetched just now/, { timeout: 10000 });
    await replaceQuery(window, 'query { ver');
    await window.keyboard.type('s');
    await expect(window.locator('.cm-tooltip-autocomplete')).toContainText('version', { timeout: 10000 });
    await window.keyboard.press('Escape');
  });

  test('shows a quiet notice when introspection is off, imports a schema file, and clears it', async () => {
    test.setTimeout(120000);
    test.info().annotations.push(
      { type: 'component', description: 'GraphQLSchemaBar.tsx' },
      { type: 'component', description: 'useGraphQLSchema.ts' },
      { type: 'component', description: 'electron/main.ts (open-file-dialog)' },
    );

    await openRequest(window, 'Locked GraphQL');

    // 1. The failed automatic fetch shows an inline notice, not a toast.
    const notice = window.getByTestId('graphql-schema-notice');
    await expect(notice).toContainText('Introspection may be disabled', { timeout: 20000 });
    await expect(window.getByTestId('graphql-schema-status')).toHaveAttribute('data-source', 'none');
    await expect(window.getByTestId('graphql-schema-status')).toHaveText(/No schema/);
    await expect(window.locator('[data-sonner-toast]')).toHaveCount(0);
    await expect(window.getByTestId('graphql-docs-toggle')).toBeDisabled();

    // 2. Import an SDL file through the (stubbed) file picker.
    const sdlPath = path.join(filesDir, 'locked.graphql');
    writeFileSync(sdlPath, 'type Query {\n  secret(code: String!): Secret\n}\n\ntype Secret { value: String }\n', 'utf8');
    const brokenPath = path.join(filesDir, 'broken.graphql');
    writeFileSync(brokenPath, 'type Query {\n  secret(: String): Secret\n}\n', 'utf8');
    const stubDialog = (filePath: string) =>
      app.electronApp.evaluate(({ dialog }, picked) => {
        const calls: unknown[] = [];
        (globalThis as { __dialogCalls?: unknown[] }).__dialogCalls = calls;
        dialog.showOpenDialog = (async (...args: unknown[]) => {
          calls.push(args[args.length - 1]);
          return { canceled: false, filePaths: [picked] };
        }) as typeof dialog.showOpenDialog;
      }, filePath);

    await stubDialog(sdlPath);
    await window.getByTestId('graphql-schema-import').click();
    const status = window.getByTestId('graphql-schema-status');
    await expect(status).toHaveText(/Schema imported from locked\.graphql/, { timeout: 15000 });
    await expect(status).toHaveAttribute('data-source', 'file');
    await expect(notice).toHaveCount(0);
    await expect(window.getByTestId('graphql-schema-refresh')).toHaveCount(0);
    const dialogOptions = await app.electronApp.evaluate(() => (globalThis as { __dialogCalls?: unknown[] }).__dialogCalls);
    expect(JSON.stringify(dialogOptions)).toContain('"graphqls"');

    // The imported schema drives completion.
    await replaceQuery(window, 'query { s');
    await window.keyboard.type('e');
    await expect(window.locator('.cm-tooltip-autocomplete')).toContainText('secret', { timeout: 10000 });
    await window.keyboard.press('Escape');

    // 3. A broken file is rejected with its line and column; the imported schema stays.
    await stubDialog(brokenPath);
    await window.getByTestId('graphql-schema-import').click();
    await expect(notice).toContainText("Couldn't import the schema: Invalid GraphQL schema: line 2, column", { timeout: 15000 });
    await expect(status).toHaveText(/Schema imported from locked\.graphql/);

    // 4. Clearing it goes back to introspection, which this server refuses.
    await window.getByTestId('graphql-schema-clear').click();
    await expect(status).toHaveAttribute('data-source', 'none', { timeout: 15000 });
    await expect(notice).toContainText('Introspection may be disabled', { timeout: 20000 });
  });
});
