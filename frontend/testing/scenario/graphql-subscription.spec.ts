import { test, expect, type Page } from '@playwright/test';
import { WebSocketServer } from 'ws';
import { useServer } from 'graphql-ws/use/ws';
import { buildSchema } from 'graphql';
import { launchApp, startLocalHttpServer, type LaunchedApp, type LocalHttpServer } from '../fixtures/launchApp.ts';

const SUB_REQUEST_ID = 'req-gql-countdown';

const subscriptionItem = {
  id: SUB_REQUEST_ID,
  funIden: SUB_REQUEST_ID,
  name: 'GraphQL Countdown',
  request: {
    funIden: SUB_REQUEST_ID,
    method: 'POST',
    header: [
      { id: 'h-ct', key: 'Content-Type', value: 'application/json' },
      { id: 'h-who', key: 'X-Client', value: 'e2e-{{userId}}' },
    ],
    auth: {
      type: 'bearer',
      authSource: 'onrequest',
      bearer: [{ id: 'b-token', key: 'token', value: 'sub-{{userId}}', type: 'string' }],
    },
    url: { raw: '/graphql', host: [], path: ['graphql'] },
    body: {
      mode: 'graphql',
      graphql: {
        query: 'subscription Count($from: Int!, $who: String) { countdown(from: $from, who: $who) }',
        variables: '{"from": 2, "who": "{{userId}}"}',
      },
    },
  },
  response: [],
};

type SeenConnection = {
  path: string;
  authorization?: string;
  client?: string;
  connectionParams?: Record<string, unknown>;
  subscribe?: { query?: string; variables?: Record<string, unknown> };
  clientMessages: string[];
  closed: boolean;
};

async function startSubscriptionServer(server: LocalHttpServer) {
  const schema = buildSchema(`
    type Query { hello: String }
    type Subscription { countdown(from: Int!, who: String): String!  ticker: Int! }
  `);
  const roots = {
    query: { hello: () => 'world' },
    subscription: {
      countdown: async function* ({ from, who }: { from: number; who?: string }) {
        for (let i = from; i >= 0; i--) {
          await new Promise((resolve) => setTimeout(resolve, 50));
          yield { countdown: `${i} for ${who}` };
        }
      },
      ticker: async function* () {
        for (let i = 0; ; i++) {
          await new Promise((resolve) => setTimeout(resolve, 100));
          yield { ticker: i };
        }
      },
    },
  };
  const connections: SeenConnection[] = [];
  const wss = new WebSocketServer({ noServer: true });
  server.server.on('upgrade', (request, socket, head) => {
    const url = request.url ?? '/';
    if (!url.startsWith('/graphql') && !url.startsWith('/subscriptions')) {
      socket.destroy();
      return;
    }
    wss.handleUpgrade(request, socket, head, (ws) => {
      const seen: SeenConnection = {
        path: url,
        authorization: request.headers.authorization,
        client: request.headers['x-client'] as string | undefined,
        clientMessages: [],
        closed: false,
      };
      connections.push(seen);
      ws.on('message', (data) => {
        const message = JSON.parse(data.toString()) as { type: string; payload?: Record<string, unknown> };
        seen.clientMessages.push(message.type);
        if (message.type === 'connection_init') seen.connectionParams = message.payload;
        if (message.type === 'subscribe') seen.subscribe = message.payload as SeenConnection['subscribe'];
      });
      ws.on('close', () => { seen.closed = true; });
      wss.emit('connection', ws, request);
    });
  });
  const disposable = useServer({ schema, roots }, wss);
  return {
    connections,
    close: async () => {
      await disposable.dispose();
      wss.close();
    },
  };
}

async function replaceEditorText(window: Page, testId: string, text: string) {
  const content = window.getByTestId(testId).locator('.cm-content');
  await content.click();
  await window.keyboard.press('ControlOrMeta+A');
  await window.keyboard.press('Delete');
  await window.keyboard.insertText(text);
}

const entries = (window: Page, direction: string) =>
  window.locator(`[data-testid="graphql-subscription-entry"][data-direction="${direction}"]`);

test.describe('GraphQL subscriptions', () => {
  let app: LaunchedApp;
  let window: LaunchedApp['window'];
  let server: LocalHttpServer;
  let ws: Awaited<ReturnType<typeof startSubscriptionServer>>;

  test.beforeAll(async () => {
    server = await startLocalHttpServer((_req, res) => {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ data: { hello: 'world' } }));
    });
    ws = await startSubscriptionServer(server);
    app = await launchApp({ baseUrl: server.baseUrl, extraItems: [subscriptionItem] });
    window = app.window;
  });

  test.afterAll(async () => {
    await app?.close();
    await ws?.close();
    await server?.close();
  });

  test('subscribes over WebSocket with resolved auth, headers and variables, and stops', async () => {
    test.setTimeout(120000);
    test.info().annotations.push(
      { type: 'component', description: 'RequestHeader.tsx' },
      { type: 'component', description: 'GraphQLSubscriptionPanel.tsx' },
      { type: 'component', description: 'electron/socketSessions.ts' },
    );

    await window.getByText('GraphQL Countdown', { exact: true }).first().click({ force: true });
    const button = window.getByTestId('graphql-subscribe-button');
    await expect(button).toHaveText('Subscribe', { timeout: 15000 });
    await expect(window.getByTestId('graphql-subscription-panel')).toBeVisible();
    await expect(window.getByTestId('graphql-subscription-status')).toHaveText('Not subscribed');

    // 1. A subscription the server completes: the request is resolved like Send.
    await button.click();
    await expect(entries(window, 'received')).toHaveCount(3, { timeout: 15000 });
    await expect(entries(window, 'received').first()).toContainText('"countdown": "2 for testing"');
    await expect(window.getByTestId('graphql-subscription-status')).toHaveText('Not subscribed', { timeout: 10000 });
    await expect(entries(window, 'info').last()).toContainText('The server completed the subscription');
    await expect(window.getByTestId('graphql-subscription-count')).toHaveText('3 messages');

    const first = ws.connections[0];
    expect(first.path).toBe('/graphql');
    expect(first.authorization).toBe('Bearer sub-testing');
    expect(first.client).toBe('e2e-testing');
    expect(first.connectionParams).toMatchObject({
      Authorization: 'Bearer sub-testing',
      headers: { Authorization: 'Bearer sub-testing', 'X-Client': 'e2e-testing' },
    });
    expect(first.subscribe?.variables).toEqual({ from: 2, who: 'testing' });

    // 2. A subscription the user stops (Ctrl+Enter toggles it).
    await window.getByRole('tab', { name: 'Body', exact: true }).click({ force: true });
    await replaceEditorText(window, 'graphql-query-editor', 'subscription Tick { ticker }');
    await window.waitForTimeout(800);
    await window.getByTestId('graphql-subscription-panel').getByRole('button', { name: 'Clear' }).click();
    await window.keyboard.press('ControlOrMeta+Enter');
    await expect(window.getByTestId('graphql-subscription-status')).toHaveText('Subscribed', { timeout: 15000 });
    await expect(button).toHaveText('Unsubscribe');
    await expect.poll(() => entries(window, 'received').count(), { timeout: 15000 }).toBeGreaterThanOrEqual(2);
    await button.click();
    await expect(window.getByTestId('graphql-subscription-status')).toHaveText('Not subscribed');
    await expect(entries(window, 'info').last()).toContainText('Unsubscribed');
    await expect.poll(() => ws.connections[1]?.closed, { timeout: 10000 }).toBe(true);
    expect(ws.connections[1].clientMessages).toEqual(['connection_init', 'subscribe', 'complete']);
    const countAfterStop = await entries(window, 'received').count();
    await window.waitForTimeout(400);
    expect(await entries(window, 'received').count()).toBe(countAfterStop);

    // 3. A separate subscription endpoint, relative to the base URL.
    const urlInput = window.getByTestId('graphql-subscription-url');
    await urlInput.fill('/subscriptions?via={{userId}}');
    await window.waitForTimeout(800);
    await button.click();
    await expect(window.getByTestId('graphql-subscription-status')).toHaveText('Subscribed', { timeout: 15000 });
    await expect.poll(() => ws.connections[2]?.path).toBe('/subscriptions?via=testing');
    await button.click();
    await expect(window.getByTestId('graphql-subscription-status')).toHaveText('Not subscribed');

    // 4. A query is sent over HTTP again.
    await replaceEditorText(window, 'graphql-query-editor', 'query { hello }');
    await expect(window.getByRole('button', { name: 'Send Request' })).toBeVisible({ timeout: 10000 });
    await expect(window.getByTestId('graphql-subscription-panel')).toHaveCount(0);
    await expect(window.getByTestId('graphql-subscription-url')).toHaveValue('/subscriptions?via={{userId}}');
  });

  test('closing the tab ends a running subscription', async () => {
    test.setTimeout(90000);
    await window.getByText('GraphQL Countdown', { exact: true }).first().click({ force: true });
    await window.getByRole('tab', { name: 'Body', exact: true }).click({ force: true });
    await replaceEditorText(window, 'graphql-query-editor', 'subscription { ticker }');
    const button = window.getByTestId('graphql-subscribe-button');
    await expect(button).toHaveText('Subscribe', { timeout: 10000 });
    const before = ws.connections.length;
    await button.click();
    await expect(window.getByTestId('graphql-subscription-status')).toHaveText('Subscribed', { timeout: 15000 });
    await expect.poll(() => ws.connections.length).toBe(before + 1);

    await window.keyboard.press('Control+w');
    await expect.poll(() => ws.connections[before]?.closed, { timeout: 10000 }).toBe(true);
    expect(ws.connections[before].clientMessages).toContain('complete');
  });
});
