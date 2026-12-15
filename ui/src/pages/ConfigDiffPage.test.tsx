/**
 * ConfigDiffPage.test.tsx
 *
 * The two sides of the comparison are named before anything is uploaded, so an
 * operator knows which file goes where.
 */
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { ConfigDiffPage } from './ConfigDiffPage';

describe('ConfigDiffPage', () => {
  it('names the original and the modified panel before any upload', () => {
    render(<ConfigDiffPage />);

    expect(screen.getByTestId('diff-panel-original-title')).toHaveTextContent('Original File');
    expect(screen.getByTestId('diff-panel-modified-title')).toHaveTextContent('Modified File');
  });
});
