/**
 * Stories for DevicesPage (/devices).
 *
 * U6: every route owes an Empty, a Loaded and an Error story, so the CI a11y
 * gate sees the screens operators use rather than only the atoms they are
 * built from. All three run through the shared page harness
 * (src/test/storybook/pageStory.tsx), which supplies the router, the
 * providers, the `<main>` landmark context and the fetch stub.
 */
import type { Meta, StoryObj } from '@storybook/react-vite';
import { devices } from '../test/storybook/fixtures';
import {
  EMPTY_ROUTES,
  LOADED_ROUTES,
  pageMeta,
  sessionResource,
  settled,
  withFailure,
} from '../test/storybook/pageStory';
import { DevicesPage } from './DevicesPage';

const meta: Meta<typeof DevicesPage> = {
  ...pageMeta('DevicesPage', DevicesPage),
  parameters: { route: '/devices' },
};

export default meta;
type Story = StoryObj<typeof DevicesPage>;

/** Fresh install: nothing running and nothing authored. */
export const Empty: Story = { parameters: { api: EMPTY_ROUTES }, play: settled() };

/** The scenario running, with data on every read. */
export const Loaded: Story = { parameters: { api: LOADED_ROUTES }, play: settled() };

/** Two devices whose walks hold rows that nothing answers. */
export const RowsLeftOut: Story = {
  parameters: {
    api: {
      ...LOADED_ROUTES,
      [sessionResource('devices')]: devices.map((device, index) =>
        index === 2
          ? device
          : {
              ...device,
              walkRowsLeftOut: {
                rows: index === 0 ? 10216 : 1,
                line: 1482,
                object:
                  'EXAMPLE-VENDOR-MIB::exampleVeryLongObjectNameOfAStatisticsTable.17301504.1.4',
              },
            },
      ),
    },
  },
  play: settled(),
};

/** The running scenario’s device list returns 500. */
export const Error: Story = {
  parameters: { api: withFailure(sessionResource('devices')) },
  play: settled(),
};
