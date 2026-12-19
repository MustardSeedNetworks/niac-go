import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { StatusRollup } from './StatusRollup';

describe('StatusRollup', () => {
  it.each([
    ['ok', 'Running'],
    ['unknown', 'No data'],
  ] as const)('names the %s state from common:rollup', (state, word) => {
    render(<StatusRollup state={state} headline="Headline" />);
    expect(screen.getByTestId('status-rollup')).toHaveTextContent(word);
  });
});
