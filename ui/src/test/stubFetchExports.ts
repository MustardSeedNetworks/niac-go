/**
 * Stubs a daemon-client module for an App-level test: every `fetch*` read
 * resolves to its entry in `responses`, or stays pending when it has none.
 * Only the reads are replaced. Replacing every export would also replace pure
 * helpers (defaultScenarioRequest() is one), and a promise where a page
 * expects its default state crashes it.
 */
export function stubFetchExports(
  actual: Record<string, unknown>,
  responses: Record<string, unknown>,
): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(actual).map(([name, value]) => [
      name,
      typeof value === 'function' && name.startsWith('fetch')
        ? () => (name in responses ? Promise.resolve(responses[name]) : new Promise(() => {}))
        : value,
    ]),
  );
}
