import { disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, test } from '@playwright/test';

/**
 * Topology DeviceNode — what needs a real React Flow canvas.
 *
 * The tooltip/accessible-name contract (focus shows it, Escape hides it with
 * focus kept, the exact label/type/IP/protocol text, no fabricated status per
 * #1354) moved to Vitest: src/pages/topology/DeviceNode.focus.test.tsx and
 * DeviceNode.tooltip.test.tsx. What stays here depends on React Flow's
 * measurement and rendering, which jsdom cannot do (TopologyPage renders with
 * `onlyRenderVisibleElements`, so a zero-size jsdom viewport draws no nodes):
 * the live Tab / Shift+Tab walk across React Flow's node wrappers, keyboard
 * moves that change the wrapper's CSS transform, nodes never going
 * `visibility: hidden` across a rebuild, and the empty-topology render.
 *
 * Each test brings its own topology via page.route rather than hoping one is
 * loaded, so a zero-node page fails instead of skipping.
 */

/** The page reads its session from /api/v1/simulation, not from the session
 *  list: AppContext takes `sessionId` off the simulation status and every
 *  runtime fetch is disabled until it is non-null. Without a running session
 *  the topology resolves empty no matter what the topology route returns. */
const SESSION_ID = 'e2e-topology';

function simulationStatus(deviceCount: number) {
  return {
    sessionId: SESSION_ID,
    selected: true,
    running: true,
    interface: 'lo0',
    configName: 'e2e-topology',
    deviceCount,
    uptimeSeconds: 42,
    sessions: [
      {
        sessionId: SESSION_ID,
        running: true,
        deviceCount,
        uptimeSeconds: 42,
      },
    ],
  };
}

/** Two devices chosen so the assertions can tell them apart: different
 *  type, different IP count, and one with a single protocol. */
const DEVICES = [
  {
    name: 'core-sw-01',
    type: 'switch',
    ips: ['10.44.0.2', '10.44.10.2', '10.44.20.2'],
    protocols: ['lldp', 'snmp', 'stp'],
  },
  {
    name: 'edge-rtr-01',
    type: 'router',
    ips: ['10.44.0.1'],
    protocols: ['bgp'],
  },
];

const TOPOLOGY = {
  nodes: DEVICES,
  links: [{ source: 'core-sw-01', target: 'edge-rtr-01', label: 'Gi0/1', discovered: false }],
};

/** The tooltip DeviceNode must produce, built from the same locale strings
 *  the component uses: `{{label}} ({{type}})`, `IPs: …`, `Protocols: …`. */
function expectedTooltip(device: (typeof DEVICES)[number]): string {
  return [
    `${device.name} (${device.type})`,
    `IPs: ${device.ips.join(', ')}`,
    `Protocols: ${device.protocols.join(', ')}`,
  ].join('\n');
}

async function serveTopology(
  page: import('@playwright/test').Page,
  opts: { devices: typeof DEVICES; topology: typeof TOPOLOGY },
) {
  const json = (body: unknown) => ({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify(body),
  });

  await page.route('**/api/v1/simulation', (route) =>
    route.fulfill(json(simulationStatus(opts.devices.length))),
  );
  await page.route('**/api/v1/sessions/*/topology', (route) => route.fulfill(json(opts.topology)));
  await page.route('**/api/v1/sessions/*/devices', (route) => route.fulfill(json(opts.devices)));
  await page.route('**/api/v1/sessions/*/neighbors', (route) => route.fulfill(json([])));
  await page.route('**/api/v1/sessions/*/stats', (route) => route.fulfill(json({})));
}

test.describe('Topology — DeviceNode tooltip contract', () => {
  test.beforeEach(async ({ page }) => {
    await disableAnimations(page);
  });

  test('each node is one named tab stop and still moves by keyboard', async ({ page }) => {
    await serveTopology(page, { devices: DEVICES, topology: TOPOLOGY });
    await page.goto('/topology');
    await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });

    const nodes = page.getByTestId('topology-device-node');
    await expect(nodes).toHaveCount(DEVICES.length);
    await expect(nodes.first()).toBeVisible();

    // A live tab-order probe, not an attribute check: React Flow wraps every
    // node in its own div, and when that wrapper is a tab stop it sits between
    // one node's button and the next with no accessible name.
    await nodes.nth(0).focus();
    await page.keyboard.press('Tab');
    await expect(nodes.nth(1)).toBeFocused();
    await expect(nodes.nth(1)).toHaveAttribute('aria-label', expectedTooltip(DEVICES[1]));
    await page.keyboard.press('Shift+Tab');
    await expect(nodes.nth(0)).toBeFocused();

    // Keyboard dragging is React Flow's: Enter selects the node and the arrow
    // keys move the selection. Its handler sits on the wrapper, so this proves
    // the keys still reach it from the button that holds focus.
    const wrapper = page.getByTestId(`rf__node-${DEVICES[0].name}`);
    const before = await wrapper.evaluate((el) => getComputedStyle(el).transform);
    await page.keyboard.press('Enter');
    // Enter is also a click on the node's button: it opens the device's details.
    await expect(page.getByRole('heading', { name: DEVICES[0].name })).toBeVisible();
    // The page rebuilds its nodes on every data poll and filter change, and
    // the selection has to survive that pass, not merely appear before it. A
    // search both devices match forces the pass without waiting for a poll.
    await page.getByRole('searchbox').fill('r');
    await expect(wrapper).toHaveClass(/\bselected\b/);
    await nodes.nth(0).focus();
    await expect(nodes.nth(0)).toBeFocused();
    await page.keyboard.press('ArrowRight');
    await expect
      .poll(() => wrapper.evaluate((el) => getComputedStyle(el).transform))
      .not.toBe(before);
  });

  test('a node rebuild never hides the canvas or drops a focused node', async ({ page }) => {
    await serveTopology(page, { devices: DEVICES, topology: TOPOLOGY });
    await page.goto('/topology');
    const nodes = page.getByTestId('topology-device-node');
    await expect(nodes).toHaveCount(DEVICES.length);
    await expect(nodes.first()).toBeVisible();

    // React Flow hides a node it has no measured size for until its resize
    // observer reports again. A rebuild that drops that size blanks every node
    // for a frame or more, and a hidden button loses focus. Whether the gap is
    // long enough to see depends on the engine, so watch for the style itself.
    await page.evaluate(() => {
      const w = window as typeof window & { hiddenNodes?: string[] };
      w.hiddenNodes = [];
      new MutationObserver((records) => {
        for (const record of records) {
          const el = record.target as HTMLElement;
          if (el.classList.contains('react-flow__node') && el.style.visibility === 'hidden') {
            w.hiddenNodes?.push(el.dataset.id ?? '?');
          }
        }
      }).observe(document.querySelector('.react-flow__nodes') as Node, {
        attributes: true,
        attributeFilter: ['style'],
        subtree: true,
      });
    });
    // A search both devices match forces the pass without waiting for a poll.
    await page.getByRole('searchbox').fill('r');
    await expect(nodes).toHaveCount(DEVICES.length);
    await nodes.nth(0).focus();
    await expect(nodes.nth(0)).toBeFocused();
    expect(
      await page.evaluate(() => (window as typeof window & { hiddenNodes?: string[] }).hiddenNodes),
    ).toEqual([]);
  });

  test('renders no nodes, and does not fail, for a session with an empty topology', async ({
    page,
  }) => {
    await serveTopology(page, { devices: [], topology: { nodes: [], links: [] } });
    await page.goto('/topology');
    await expect(page.getByTestId('page-header-title')).toBeVisible({ timeout: 10000 });

    // The empty state is a real state with its own assertion, rather than the
    // reason the other tests do not run.
    await expect(page.getByTestId('topology-device-node')).toHaveCount(0);
  });
});
