// SPDX-License-Identifier: MIT

import type {SidebarsConfig} from '@docusaurus/plugin-content-docs';

const sidebars: SidebarsConfig = {
  docs: [
    'intro',
    'getting-started',
    'how-it-works',
    {
      type: 'category',
      label: 'Guides',
      collapsed: false,
      items: [
        'guides/connect-your-csms',
        'guides/one-station',
        'guides/charger-types',
        'guides/scripts',
        'guides/network-and-faults',
        'guides/fleets',
        'guides/cars-and-events',
        'guides/terminal-interface',
        'guides/ai-agents',
        'guides/ci',
        'guides/docker-image',
      ],
    },
    {
      type: 'category',
      label: 'Reference',
      collapsed: false,
      items: [
        'reference/cli',
        'reference/actions',
        'reference/station-profile',
        'reference/fleet-file',
        'reference/ocpp-messages',
        'reference/grpc-api',
      ],
    },
    'measurements',
    'virtual-evse-or-octane',
    'troubleshooting',
    'faq',
  ],
};

export default sidebars;
