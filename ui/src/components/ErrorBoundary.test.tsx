/**
 * niac's boundaries over the shared one: the translated copy, the error
 * reporter, and the stale-build notice. The boundary mechanism is tested in
 * ui-shared.
 */
import { PageLoadError } from '@mustardseednetworks/ui-shared/lazyPage';
import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { reportError } from '../utils/error-reporter';
import { ErrorBoundary, PageErrorBoundary } from './ErrorBoundary';

vi.mock('../utils/error-reporter', () => ({ reportError: vi.fn() }));

function Throws(): never {
  throw new Error('Test render error');
}

// A page whose code could not be loaded, as lazyPage reports it after its reload.
function StaleChunk(): never {
  throw new PageLoadError(new TypeError('Failed to fetch dynamically imported module'));
}

beforeEach(() => {
  // React logs every caught render error; the boundary under test is the point.
  vi.spyOn(console, 'error').mockImplementation(() => undefined);
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.mocked(reportError).mockClear();
});

describe('ErrorBoundary', () => {
  it('renders its children when nothing throws', () => {
    render(
      <ErrorBoundary>
        <div>Safe content</div>
      </ErrorBoundary>,
    );
    expect(screen.getByText('Safe content')).toBeInTheDocument();
  });

  it('shows the translated fallback and reports the error', () => {
    render(
      <ErrorBoundary>
        <Throws />
      </ErrorBoundary>,
    );

    expect(screen.getByTestId('error-boundary-fallback')).toHaveTextContent('Something went wrong');
    expect(screen.getByRole('button', { name: 'Reload Page' })).toBeInTheDocument();
    expect(reportError).toHaveBeenCalledWith(expect.any(Error), 'ErrorBoundary');
  });
});

describe('PageErrorBoundary', () => {
  it('renders the page-level fallback with retry and reload', () => {
    render(
      <PageErrorBoundary>
        <Throws />
      </PageErrorBoundary>,
    );

    expect(screen.getByTestId('page-error-boundary-fallback')).toHaveTextContent(
      'This page stopped working',
    );
    // The text names where the cause was recorded, so the operator has a next step.
    expect(screen.getByText(/\[UI\] client error/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
    expect(reportError).toHaveBeenCalledWith(expect.any(Error), 'ErrorBoundary');
  });

  it('tells the operator to reload when the page code is from an earlier build', () => {
    render(
      <PageErrorBoundary>
        <StaleChunk />
      </PageErrorBoundary>,
    );

    expect(screen.getByTestId('page-error-boundary')).toHaveAttribute(
      'data-error-kind',
      'page-load',
    );
    expect(screen.getByText('NIAC was updated')).toBeInTheDocument();
    // Retrying in place cannot load a chunk React.lazy already failed on.
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
    expect(screen.getByTestId('page-error-reload')).toBeInTheDocument();
  });
});
