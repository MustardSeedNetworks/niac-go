import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import '../i18n';
import { HostWarnings } from './HostWarnings';

const taken = {
  code: 'host_ipv6_autoconf',
  field: 'interface',
  message: "The host's own interface en10 took the simulated address fd00:51:c8::9.",
  hint: 'In System Settings > Network, set Configure IPv6 to Link-local only.',
};

describe('HostWarnings', () => {
  it('renders nothing without warnings', () => {
    const { container } = render(<HostWarnings warnings={undefined} />);
    expect(container).toBeEmptyDOMElement();
    render(<HostWarnings warnings={[]} data-testid="empty" />);
    expect(screen.queryByTestId('empty')).not.toBeInTheDocument();
  });

  it('shows each warning with what to do about it', () => {
    render(<HostWarnings warnings={[taken]} data-testid="running-host-warnings" />);
    const shown = screen.getByTestId('running-host-warnings');

    expect(shown).toHaveAttribute('role', 'status');
    expect(shown).toHaveTextContent('The NIAC host will interfere with this simulation');
    expect(within(shown).getByTestId('host-warning')).toHaveTextContent(
      'took the simulated address',
    );
    expect(within(shown).getByTestId('host-warning-hint')).toHaveTextContent(
      'What to do: In System Settings > Network, set Configure IPv6 to Link-local only.',
    );
  });
});
