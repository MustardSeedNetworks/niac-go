import { render, screen } from '@testing-library/react';
import { Suspense } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PageErrorBoundary } from '../components/ErrorBoundary';
import { lazyPage, PageLoadError } from './lazy-page';

function Loaded() {
  return <p>Loaded page</p>;
}

function mount(load: () => Promise<typeof Loaded>) {
  const Page = lazyPage(load);
  render(
    <PageErrorBoundary>
      <Suspense fallback={<p>Loading</p>}>
        <Page />
      </Suspense>
    </PageErrorBoundary>,
  );
}

describe('lazyPage', () => {
  const reload = vi.fn();
  const originalLocation = window.location;
  const originalConsoleError = console.error;

  beforeEach(() => {
    sessionStorage.clear();
    reload.mockReset();
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...originalLocation, reload },
    });
    // React logs the error a boundary caught; the boundary's output is the assertion.
    console.error = () => {};
  });

  afterEach(() => {
    Object.defineProperty(window, 'location', { configurable: true, value: originalLocation });
    console.error = originalConsoleError;
  });

  it('renders the page its loader resolves', async () => {
    mount(async () => Loaded);
    expect(await screen.findByText('Loaded page')).toBeInTheDocument();
    expect(reload).not.toHaveBeenCalled();
  });

  it('reloads once when the chunk will not load', async () => {
    mount(() => Promise.reject(new TypeError('Failed to fetch dynamically imported module')));
    await vi.waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
    expect(screen.getByText('Loading')).toBeInTheDocument();
  });

  it('shows the update notice when the chunk still fails right after the reload', async () => {
    sessionStorage.setItem('niac:page-load-reload', String(Date.now()));
    mount(() => Promise.reject(new TypeError('Importing a module script failed.')));
    const boundary = await screen.findByTestId('page-error-boundary');
    expect(boundary).toHaveAttribute('data-error-kind', 'page-load');
    expect(reload).not.toHaveBeenCalled();
  });

  it('wraps the loader failure so its cause is kept', () => {
    const cause = new TypeError('Failed to fetch dynamically imported module');
    const error = new PageLoadError(cause);
    expect(error.cause).toBe(cause);
    expect(error.name).toBe('PageLoadError');
  });
});
