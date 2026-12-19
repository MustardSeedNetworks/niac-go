/**
 * niac's resolved colour tokens: the shared theme, then niac's own sheets.
 * `src` lets a theme test read the component it measures.
 */
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { loadPalette, type Mode } from '@mustardseednetworks/ui-shared/test/palette';

export const src = resolve(dirname(fileURLToPath(import.meta.url)), '..');

export function palette(mode: Mode): Map<string, string> {
  return loadPalette(mode, [join(src, 'theme/product-niac.css'), join(src, 'index.css')]);
}
