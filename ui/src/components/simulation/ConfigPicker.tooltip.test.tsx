/**
 * ConfigPicker.tooltip.test.tsx — the file picker explains itself to the
 * keyboard: its description sits on the file input, which is what takes focus.
 */
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import '../../i18n';
import { isTooltipShown, tooltipOf } from '../../test/tooltipDom';
import { ConfigPicker } from './ConfigPicker';

vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));
vi.mock('../../api/client', () => ({ importConfig: vi.fn() }));
vi.mock('../../api/library-client', () => ({
  fetchLibraryNetworks: () => Promise.resolve([]),
  duplicateLibraryNetwork: vi.fn(),
}));

describe('ConfigPicker local file input', () => {
  it('shows its description on keyboard focus and closes it with Escape, keeping focus', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <ConfigPicker
          selection={{ source: null, name: '' }}
          onSelectUserConfig={vi.fn()}
          onUpload={vi.fn()}
          uploadFile={null}
        />
      </MemoryRouter>,
    );
    const upload = await screen.findByTestId('config-upload');
    const bubble = tooltipOf(upload);

    act(() => upload.focus());
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    expect(upload).toHaveAccessibleDescription(/.+/);

    await user.keyboard('{Escape}');
    expect(isTooltipShown(bubble)).toBe(false);
    expect(upload).toHaveFocus();
  });
});
