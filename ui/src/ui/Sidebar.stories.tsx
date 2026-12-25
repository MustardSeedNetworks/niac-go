/**
 * SidebarLayout primitive stories (Wave 5 / niac-W5-2c).
 *
 * SidebarLayout consumes React Router (Link) + an AppNavGroup
 * array. Wrap in MemoryRouter and pass a synthetic nav tree.
 */

import type { AppNavGroup } from '@mustardseednetworks/ui-shared/AppNav';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { Activity, Cog, Layers, Network, ScrollText, Sliders, Workflow } from 'lucide-react';
import { MemoryRouter } from 'react-router';
import { testFooter } from '../test/railFooter';
import { SidebarLayout } from './Sidebar';

const sampleGroups: AppNavGroup[] = [
  {
    id: 'network',
    label: 'Network',
    items: [
      { path: '/devices', label: 'Devices', icon: Network },
      { path: '/topology', label: 'Topology', icon: Workflow },
    ],
  },
  {
    id: 'protocols',
    label: 'Protocols',
    items: [
      { path: '/protocols/dhcp', label: 'DHCP', icon: Layers },
      { path: '/protocols/dns', label: 'DNS', icon: Layers },
      { path: '/protocols/snmp', label: 'SNMP', icon: Layers },
    ],
  },
  {
    id: 'operations',
    label: 'Operations',
    items: [
      { path: '/simulation', label: 'Simulation', icon: Activity },
      { path: '/logs', label: 'Logs', icon: ScrollText },
      { path: '/settings', label: 'Settings', icon: Cog },
      { path: '/advanced', label: 'Advanced', icon: Sliders },
    ],
  },
];

const meta: Meta<typeof SidebarLayout> = {
  title: 'UI/SidebarLayout',
  component: SidebarLayout,
  parameters: { layout: 'fullscreen' },
  decorators: [
    (Story, ctx) => {
      const path = (ctx.parameters.path as string | undefined) ?? '/devices';
      return (
        <MemoryRouter initialEntries={[path]}>
          <Story />
        </MemoryRouter>
      );
    },
  ],
};
export default meta;

type Story = StoryObj<typeof SidebarLayout>;

const PageContent = ({ title }: { title: string }) => (
  <div className="p-8">
    <h1 className="heading-1">{title}</h1>
    <p className="text-text-muted mt-2">Routed page content goes here.</p>
  </div>
);

export const Default: Story = {
  args: {
    groups: sampleGroups,
    footer: testFooter,
    children: <PageContent title="Devices" />,
  },
};

export const NoVersionFooter: Story = {
  args: {
    groups: sampleGroups,
    footer: testFooter,
    children: <PageContent title="Simulation" />,
  },
  parameters: { path: '/simulation' },
};
