import { render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { ApiTokenNotice } from './ApiTokenNotice';

const fetchApiTokenStatus = vi.hoisted(() => vi.fn());
vi.mock('../api/api-tokens', () => ({ fetchApiTokenStatus }));

describe('ApiTokenNotice', () => {
  beforeEach(async () => {
    fetchApiTokenStatus.mockReset();
    await i18n.changeLanguage('en');
  });

  it('says that no token works when the file does not load, and why', async () => {
    fetchApiTokenStatus.mockResolvedValue({
      file: '/etc/niac/tokens.json',
      problem: 'no such file or directory',
    });
    render(<ApiTokenNotice />);
    const notice = await screen.findByTestId('api-token-notice');
    expect(notice).toHaveTextContent('no API token works');
    expect(notice).toHaveTextContent('/etc/niac/tokens.json');
    expect(notice).toHaveTextContent('no such file or directory');
  });

  it('names the entries that do not work and the command that helps', async () => {
    fetchApiTokenStatus.mockResolvedValue({
      file: '/etc/niac/tokens.json',
      unusable: ['entry 1, without a name', 'entry 3, "lab"'],
    });
    render(<ApiTokenNotice />);
    const notice = await screen.findByTestId('api-token-notice');
    expect(notice).toHaveTextContent('entry 1, without a name; entry 3, "lab"');
    expect(notice).toHaveTextContent('niac token create');
  });

  it.each([
    ['the file loads', () => Promise.resolve({})],
    ['the check fails', () => Promise.reject(new Error('offline'))],
  ])('shows nothing when %s', async (_name, answer) => {
    fetchApiTokenStatus.mockImplementation(answer);
    const { container } = render(<ApiTokenNotice />);
    await waitFor(() => expect(fetchApiTokenStatus).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });
});
