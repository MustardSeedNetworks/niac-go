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

  it('says how many tokens are not accepted, in which file and what to run', async () => {
    fetchApiTokenStatus.mockResolvedValue({ notAccepted: 2, file: '/etc/niac/tokens.json' });
    render(<ApiTokenNotice />);
    const notice = await screen.findByTestId('api-token-notice');
    expect(notice).toHaveTextContent('2 API tokens');
    expect(notice).toHaveTextContent('/etc/niac/tokens.json');
    expect(notice).toHaveTextContent('niac token hash --save');
  });

  it('says that no token works when the file does not load, and why', async () => {
    fetchApiTokenStatus.mockResolvedValue({
      notAccepted: 0,
      file: '/etc/niac/tokens.json',
      problem: 'no such file or directory',
    });
    render(<ApiTokenNotice />);
    const notice = await screen.findByTestId('api-token-notice');
    expect(notice).toHaveTextContent('no API token works');
    expect(notice).toHaveTextContent('/etc/niac/tokens.json');
    expect(notice).toHaveTextContent('no such file or directory');
  });

  it.each([
    ['every token is accepted', () => Promise.resolve({ notAccepted: 0 })],
    ['the check fails', () => Promise.reject(new Error('offline'))],
  ])('shows nothing when %s', async (_name, answer) => {
    fetchApiTokenStatus.mockImplementation(answer);
    const { container } = render(<ApiTokenNotice />);
    await waitFor(() => expect(fetchApiTokenStatus).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });
});
