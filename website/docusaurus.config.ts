// SPDX-License-Identifier: MIT

import type {Config} from '@docusaurus/types';
import type * as Preset from '@docusaurus/preset-classic';

const REPO = 'https://github.com/evcorehq/virtual-evse';

const config: Config = {
  title: 'virtual-evse',
  tagline: 'Virtual charging stations that run the real EVerest stack, to test your CSMS',
  favicon: 'img/favicon.svg',

  url: 'https://evcorehq.github.io',
  baseUrl: '/virtual-evse/',

  organizationName: 'evcorehq',
  projectName: 'virtual-evse',

  onBrokenLinks: 'throw',
  onBrokenAnchors: 'throw',

  markdown: {
    hooks: {
      onBrokenMarkdownLinks: 'throw',
    },
  },

  i18n: {
    defaultLocale: 'en',
    locales: ['en'],
  },

  presets: [
    [
      'classic',
      {
        docs: {
          sidebarPath: './sidebars.ts',
          editUrl: `${REPO}/tree/main/website/`,
        },
        blog: false,
        theme: {
          customCss: './src/css/custom.css',
        },
      } satisfies Preset.Options,
    ],
  ],

  plugins: [
    [
      require.resolve('@easyops-cn/docusaurus-search-local'),
      {
        hashed: true,
        indexBlog: false,
        docsRouteBasePath: '/docs',
      },
    ],
  ],

  themeConfig: {
    // The picture of a shared link.
    image: 'img/preview.png',
    metadata: [
      {
        name: 'keywords',
        content:
          'OCPP simulator, virtual charging station, EVerest, CSMS testing, OCPP 1.6, OCPP 2.0.1, OCPP 2.1, EV charging, charge point simulator, EVSE',
      },
    ],
    colorMode: {
      defaultMode: 'dark',
      respectPrefersColorScheme: true,
    },
    navbar: {
      title: 'virtual-evse',
      hideOnScroll: true,
      logo: {
        alt: 'virtual-evse',
        src: 'img/logo.svg',
      },
      items: [
        {type: 'docSidebar', sidebarId: 'docs', position: 'left', label: 'Docs'},
        {to: '/docs/getting-started', label: 'Get started', position: 'left'},
        {to: '/docs/guides/fleets', label: 'Fleets', position: 'left'},
        {to: '/docs/guides/ci', label: 'CI', position: 'left'},
        {to: '/docs/measurements', label: 'Measurements', position: 'left'},
        {to: '/docs/faq', label: 'Questions', position: 'left'},
        {href: REPO, label: 'GitHub', position: 'right'},
      ],
    },
    footer: {
      style: 'dark',
      links: [
        {
          title: 'Use it',
          items: [
            {label: 'Get started', to: '/docs/getting-started'},
            {label: 'Connect your CSMS', to: '/docs/guides/connect-your-csms'},
            {label: 'Fleets', to: '/docs/guides/fleets'},
            {label: 'Terminal interface', to: '/docs/guides/terminal-interface'},
            {label: 'CI', to: '/docs/guides/ci'},
          ],
        },
        {
          title: 'Look it up',
          items: [
            {label: 'Commands', to: '/docs/reference/cli'},
            {label: 'Script actions', to: '/docs/reference/actions'},
            {label: 'OCPP messages', to: '/docs/reference/ocpp-messages'},
            {label: 'Troubleshooting', to: '/docs/troubleshooting'},
          ],
        },
        {
          title: 'Project',
          items: [
            {label: 'GitHub', href: REPO},
            {label: 'Releases', href: `${REPO}/releases`},
            {label: 'Octane', href: 'https://evcorehq.github.io/octane/'},
            {label: 'EVerest', href: 'https://github.com/EVerest/everest-core'},
          ],
        },
      ],
      copyright: `MIT · © ${new Date().getFullYear()} Alexis Sánchez · virtual-evse is not affiliated with or endorsed by EVerest or the Open Charge Alliance.`,
    },
    prism: {
      additionalLanguages: ['bash', 'yaml', 'json', 'go'],
    },
  } satisfies Preset.ThemeConfig,
};

export default config;
