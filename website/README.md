# Website

The site at <https://evcorehq.github.io/virtual-evse/>, built with
[Docusaurus](https://docusaurus.io/). It needs Node.js 26, pnpm and Go.

```sh
cd website
corepack enable
pnpm install
pnpm start      # the site on this machine, with live reload
pnpm typecheck
pnpm build      # fails on a broken link
```

| Path | What it holds |
| --- | --- |
| `docs/` | The guides and the reference |
| `src/pages/index.tsx` | The home page |
| `src/components/` | The charts, the message explorer, the videos |
| `data/` | The recorded runs behind the charts |
| `static/` | The videos and the pictures. [How to record them](../docs/recordings/README.md) |
| `scripts/generate.mjs` | Writes the page with every command, the example files and the newest release, before each build |

The workflow [docs.yml](../.github/workflows/docs.yml) builds the site for each
pull request that changes it, and publishes it from `main`.
