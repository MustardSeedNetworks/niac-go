import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import '../i18n';
import { ToastProvider } from '../ui/Toast';
import { useMenuCopy } from './useCopy';

function MenuItem() {
  const copy = useMenuCopy();
  return (
    <button type="button" onClick={() => copy('sw1')}>
      Copy name
    </button>
  );
}

function clickCopy() {
  render(
    <ToastProvider>
      <MenuItem />
    </ToastProvider>,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Copy name' }));
}

afterEach(() => vi.unstubAllGlobals());

describe('useMenuCopy', () => {
  it('copies and says so', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    clickCopy();
    expect(await screen.findByText('Copied')).toBeInTheDocument();
    expect(writeText).toHaveBeenCalledWith('sw1');
  });

  it('says the copy failed where there is no clipboard', async () => {
    vi.stubGlobal('navigator', {});
    clickCopy();
    expect(await screen.findByText('Copy failed')).toBeInTheDocument();
  });
});
