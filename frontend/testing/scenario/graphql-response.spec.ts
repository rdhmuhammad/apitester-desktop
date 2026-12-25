import { test, expect } from '@playwright/test';
import { launchApp, startLocalHttpServer, type LaunchedApp, type LocalHttpServer } from '../fixtures/launchApp.ts';

function graphqlItem(id: string, name: string, url: string, script = '') {
  return {
    id,
    funIden: id,
    name,
    event: script ? [{ listen: 'test', script: { type: 'text/javascript', exec: script.split('\n') } }] : [],
    request: {
      funIden: id,
      method: 'POST',
      header: [{ id: `${id}-ct`, key: 'Content-Type', value: 'application/json' }],
      url: { raw: url, host: [], path: [url.replace(/^\//, '')] },
      body: { mode: 'graphql', graphql: { query: 'query { user(id: 1) { friends { name } } }', variables: '' } },
    },
    response: [],
  };
}

const ERRORS_REPLY = {
  data: { user: null },
  errors: [
    {
      message: 'User not found',
      path: ['user', 'friends', 0],
      locations: [{ line: 1, column: 9 }],
      extensions: { code: 'NOT_FOUND', requestId: 'r-1' },
    },
    { message: 'Rate limited' },
  ],
};

test.describe('GraphQL responses', () => {
  let app: LaunchedApp;
  let window: LaunchedApp['window'];
  let server: LocalHttpServer;

  test.beforeAll(async () => {
    server = await startLocalHttpServer((req, res) => {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      // Introspection is refused, so the editor shows no schema; the errors case replies with errors on HTTP 200.
      if (req.body.includes('IntrospectionQuery')) {
        res.end(JSON.stringify({ errors: [{ message: 'introspection disabled' }] }));
      } else if (req.url.startsWith('/errors')) {
        res.end(JSON.stringify(ERRORS_REPLY));
      } else {
        res.end(JSON.stringify({ data: { user: { friends: [] } } }));
      }
    });
    app = await launchApp({
      baseUrl: server.baseUrl,
      extraItems: [
        graphqlItem('req-gql-errors', 'GraphQL Errors', '/errors', "pm.test('sees GraphQL errors', () => {\n  pm.expect(pm.response.json().errors[0].message).to.equal('User not found');\n});"),
        graphqlItem('req-gql-ok', 'GraphQL OK', '/ok'),
      ],
    });
    window = app.window;
  });

  test.afterAll(async () => {
    await app?.close();
    await server?.close();
  });

  test('shows a GraphQL errors badge and list on HTTP 200, and scripts read the errors', async () => {
    test.setTimeout(90000);
    test.info().annotations.push({ type: 'component', description: 'ResponseView.tsx' });

    await window.getByText('GraphQL Errors', { exact: true }).first().click({ force: true });
    const sendBtn = window.getByRole('button', { name: /Send Request/i });
    await expect(sendBtn).toBeEnabled({ timeout: 15000 });
    await sendBtn.click();

    // 1. HTTP 200, yet the badge counts the errors.
    const badge = window.getByTestId('graphql-errors-badge');
    await expect(badge).toHaveText('GraphQL errors (2)', { timeout: 15000 });
    await expect(window.getByText('200 OK').first()).toBeVisible();

    // 2. The badge opens the errors list: message, code, path, location, other extensions.
    await badge.click();
    const items = window.getByTestId('graphql-error-item');
    await expect(items).toHaveCount(2);
    await expect(items.nth(0)).toContainText('User not found');
    await expect(items.nth(0)).toContainText('NOT_FOUND');
    await expect(items.nth(0)).toContainText('at user.friends[0] · line 1, column 9');
    await expect(items.nth(0)).toContainText('"requestId": "r-1"');
    await expect(items.nth(1)).toHaveText('Rate limited');

    // 3. The test script read pm.response.json().errors.
    await window.getByRole('tab', { name: 'Console', exact: true }).click();
    await expect(window.getByText('sees GraphQL errors').first()).toBeVisible({ timeout: 10000 });

    // 4. A response without errors has no badge and no errors tab.
    await window.getByText('GraphQL OK', { exact: true }).first().click({ force: true });
    await expect(sendBtn).toBeEnabled({ timeout: 15000 });
    await sendBtn.click();
    await expect(window.getByText('"friends"').first()).toBeVisible({ timeout: 15000 });
    await expect(window.getByTestId('graphql-errors-badge')).toHaveCount(0);
    await expect(window.getByTestId('graphql-errors-tab')).toHaveCount(0);
  });
});
