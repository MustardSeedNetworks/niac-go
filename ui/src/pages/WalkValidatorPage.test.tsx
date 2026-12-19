// This isolated component fixture represents an authenticated operator.
vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

/**
 * WalkValidatorPage.test.tsx
 *
 * Data-safety regression test: "Auto-fix" rewrites the walk file in place
 * (the .bak safety net was previously mentioned only in a hover tooltip).
 * Clicking it must open a confirmation naming the target file and the
 * .bak behavior, and the file must only be rewritten after the user
 * confirms — never on the click itself.
 */

import { renderWithToasts } from '@mustardseednetworks/ui-shared/test/renderWithToasts';
import { fireEvent, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { required } from '../test/required';
import { WalkValidatorPage } from './WalkValidatorPage';

const fetchLibraryWalks = vi.fn();
const fixWalk = vi.fn();
const validateWalk = vi.fn();
const validateAllWalks = vi.fn();

const simulation = { running: true };
vi.mock('../hooks/useSimulationStatus', () => ({
  useSimulationStatus: () => ({ data: { running: simulation.running } }),
}));

vi.mock('../api/client', () => ({
  fixWalk: (filename: string) => fixWalk(filename),
  validateWalk: (filename: string) => validateWalk(filename),
  validateAllWalks: () => validateAllWalks(),
}));
vi.mock('../api/library-client', () => ({
  fetchLibraryWalks: () => fetchLibraryWalks(),
}));

const files = [
  { name: 'cisco/c3900.walk', sizeBytes: 2048, modifiedAt: '', source: 'user', edited: false },
];

afterEach(() => {
  vi.clearAllMocks();
});

describe('WalkValidatorPage — Auto-fix confirmation', () => {
  it('does not rewrite the file on the Auto-fix click alone', async () => {
    fetchLibraryWalks.mockResolvedValue(files);
    renderWithToasts(<WalkValidatorPage />);

    await waitFor(() => expect(screen.getByText(/cisco\/c3900\.walk/)).toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: /auto-fix/i }));

    expect(fixWalk).not.toHaveBeenCalled();
    expect(screen.getByRole('heading', { name: /auto-fix walk file/i })).toBeInTheDocument();
    expect(screen.getByText(/backup of the original is created/i)).toBeInTheDocument();
  });

  it('calls fixWalk only after the user confirms', async () => {
    fetchLibraryWalks.mockResolvedValue(files);
    fixWalk.mockResolvedValueOnce({
      message: 'Fixed',
      result: { totalLines: 1, validLines: 1, valid: true, issues: [], fixedCount: 1 },
    });
    renderWithToasts(<WalkValidatorPage />);

    await waitFor(() => expect(screen.getByText(/cisco\/c3900\.walk/)).toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: /auto-fix/i }));
    const confirmButtons = screen.getAllByRole('button', { name: /auto-fix/i });
    // The dialog's confirm button is the last "Auto-fix"-labeled control.
    fireEvent.click(required(confirmButtons.at(-1), 'the last confirm button'));

    await waitFor(() => expect(fixWalk).toHaveBeenCalledWith('cisco/c3900.walk'));
  });

  it('cancels without calling fixWalk', async () => {
    fetchLibraryWalks.mockResolvedValue(files);
    renderWithToasts(<WalkValidatorPage />);

    await waitFor(() => expect(screen.getByText(/cisco\/c3900\.walk/)).toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: /auto-fix/i }));
    fireEvent.click(screen.getByRole('button', { name: /cancel/i }));

    expect(fixWalk).not.toHaveBeenCalled();
    expect(screen.queryByRole('heading', { name: /auto-fix walk file/i })).not.toBeInTheDocument();
  });
});

describe('WalkValidatorPage — Validate all', () => {
  it('renders a per-file results table on success', async () => {
    fetchLibraryWalks.mockResolvedValue(files);
    validateAllWalks.mockResolvedValueOnce({
      success: false,
      message: '1 of 2 walk files have issues',
      totalFiles: 2,
      invalidFiles: 1,
      totalIssues: 3,
      results: {
        'cisco/c3900.walk': {
          filename: 'cisco/c3900.walk',
          valid: true,
          totalLines: 10,
          validLines: 10,
          issues: [],
        },
        'juniper/mx.walk': {
          filename: 'juniper/mx.walk',
          valid: false,
          totalLines: 5,
          validLines: 2,
          issues: [
            {
              line: 0,
              severity: 'error',
              message: 'walk file not found',
              original: '',
              autoFix: false,
            },
          ],
        },
      },
    });

    renderWithToasts(<WalkValidatorPage />);

    await waitFor(() => expect(screen.getByText(/cisco\/c3900\.walk/)).toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: /validate running walks/i }));

    await waitFor(() => expect(validateAllWalks).toHaveBeenCalledTimes(1));

    expect(await screen.findByText('1 of 2 walk files have issues')).toBeInTheDocument();
    expect(screen.getByText('juniper/mx.walk')).toBeInTheDocument();
    expect(screen.getAllByText(/valid/i).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/invalid/i).length).toBeGreaterThan(0);
  });

  it('surfaces a failed batch validation as a toast', async () => {
    fetchLibraryWalks.mockResolvedValue(files);
    validateAllWalks.mockRejectedValueOnce(new Error('daemon unavailable'));

    renderWithToasts(<WalkValidatorPage />);

    await waitFor(() => expect(screen.getByText(/cisco\/c3900\.walk/)).toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: /validate running walks/i }));

    expect(await screen.findByRole('alert')).toHaveTextContent('daemon unavailable');
  });
});

describe('WalkValidatorPage — Validate running walks while idle', () => {
  afterEach(() => {
    simulation.running = true;
  });

  it('is unavailable with nothing running and says what to do first', async () => {
    simulation.running = false;
    fetchLibraryWalks.mockResolvedValue(files);

    renderWithToasts(<WalkValidatorPage />);

    const button = await screen.findByTestId('walk-validate-running');
    // Unavailable but focusable, so a keyboard user can still read why.
    expect(button).toHaveAttribute('aria-disabled', 'true');
    fireEvent.click(button);
    expect(validateAllWalks).not.toHaveBeenCalled();
    expect(button).toHaveAccessibleDescription(/Start a simulation first/);
  });
});

describe('WalkValidatorPage — OID column and filter', () => {
  const validateResult = {
    message: 'Walk file has 2 issues',
    result: {
      totalLines: 2,
      validLines: 0,
      valid: false,
      issues: [
        {
          line: 1,
          severity: 'warning',
          message: "Type 'strng' appears to be misspelled",
          original: '.1.3.6.1.2.1.1.5.0 = strng: "router1"',
          autoFix: true,
          oid: '.1.3.6.1.2.1.1.5.0',
        },
        {
          line: 2,
          severity: 'error',
          message: "Missing ':' separator between type and value",
          original: '.1.3.6.1.4.1.9.1.1 = STRINGnope',
          autoFix: false,
          oid: '.1.3.6.1.4.1.9.1.1',
        },
      ],
    },
  };

  it('renders the OID for each issue in the results table', async () => {
    fetchLibraryWalks.mockResolvedValue(files);
    validateWalk.mockResolvedValueOnce(validateResult);
    renderWithToasts(<WalkValidatorPage />);

    await waitFor(() => expect(screen.getByText(/cisco\/c3900\.walk/)).toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: /^validate$/i }));

    expect(await screen.findByText('.1.3.6.1.2.1.1.5.0')).toBeInTheDocument();
    expect(screen.getByText('.1.3.6.1.4.1.9.1.1')).toBeInTheDocument();
  });

  it('narrows the displayed issues by OID substring', async () => {
    fetchLibraryWalks.mockResolvedValue(files);
    validateWalk.mockResolvedValueOnce(validateResult);
    renderWithToasts(<WalkValidatorPage />);

    await waitFor(() => expect(screen.getByText(/cisco\/c3900\.walk/)).toBeInTheDocument());
    fireEvent.click(screen.getByRole('button', { name: /^validate$/i }));

    await waitFor(() => expect(screen.getByText('.1.3.6.1.2.1.1.5.0')).toBeInTheDocument());
    expect(screen.getByText('.1.3.6.1.4.1.9.1.1')).toBeInTheDocument();

    const filterInput = screen.getByPlaceholderText(/1\.3\.6\.1\.2\.1\.1/);
    fireEvent.change(filterInput, { target: { value: '9.1.1' } });

    await waitFor(() => expect(screen.queryByText('.1.3.6.1.2.1.1.5.0')).not.toBeInTheDocument());
    expect(screen.getByText('.1.3.6.1.4.1.9.1.1')).toBeInTheDocument();
  });

  it('localizes the actions and the result summary (niac-go#2403)', async () => {
    await i18n.changeLanguage('es');
    try {
      fetchLibraryWalks.mockResolvedValue(files);
      validateWalk.mockResolvedValueOnce(validateResult);
      renderWithToasts(<WalkValidatorPage />);

      await waitFor(() => expect(screen.getByText(/cisco\/c3900\.walk/)).toBeInTheDocument());
      expect(screen.getByRole('button', { name: 'Corregir automáticamente' })).toBeInTheDocument();
      fireEvent.click(screen.getByRole('button', { name: 'Validar' }));

      expect(await screen.findByText('2 líneas, 0 válidas')).toBeInTheDocument();
      expect(screen.getByText('NO VÁLIDO')).toBeInTheDocument();
    } finally {
      await i18n.changeLanguage('en');
    }
  });
});
