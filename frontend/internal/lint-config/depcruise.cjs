const fs = require('node:fs')
const path = require('node:path')

const uiPkg = JSON.parse(
  fs.readFileSync(path.resolve(__dirname, '../../packages/ui/package.json'), 'utf8'),
)
const uiEncapsulatedDeps = Object.keys(uiPkg.dependencies || {})
  .filter(name => !name.startsWith('@dokidoki/'))
  .map(name => name.replaceAll(/[.*+?^${}()|[\]\\]/g, '\\$&'))
  .join('|')

/** @type {import('dependency-cruiser').IConfiguration} */
module.exports = {
  forbidden: [
    {
      name: 'no-circular',
      severity: 'error',
      comment: 'Circular dependencies are forbidden across packages and layers.',
      from: {},
      to: { circular: true },
    },
    {
      name: 'kernel-pure-ts',
      severity: 'error',
      comment: '@dokidoki/kernel must remain pure TypeScript with zero Vue, Nuxt, or product package imports.',
      from: { path: '^packages/kernel/' },
      to: {
        path: `^(?:apps/|layers/|packages/(?!kernel/)|(?:^|(?:^|/)node_modules/)(?:vue|nuxt|@nuxt|pinia|ofetch|@tanstack|${uiEncapsulatedDeps})(?:/|$))`,
      },
    },
    {
      name: 'contracts-depends-only-on-kernel',
      severity: 'error',
      comment: '@dokidoki/contracts may depend only on @dokidoki/kernel and standard types.',
      from: { path: '^packages/contracts/' },
      to: {
        path: `^(?:apps/|layers/|packages/(?!contracts/|kernel/)|(?:^|(?:^|/)node_modules/)(?:vue|nuxt|@nuxt|pinia|ofetch|@tanstack|${uiEncapsulatedDeps})(?:/|$))`,
      },
    },
    {
      name: 'packages-no-upward-import',
      severity: 'error',
      comment: 'packages/* must never depend on layers/* or apps/*.',
      from: { path: '^packages/' },
      to: { path: '^(?:layers/|apps/)' },
    },
    {
      name: 'ui-no-api-sdk',
      severity: 'error',
      comment: '@dokidoki/ui must remain transport-agnostic and never depend on @dokidoki/api-sdk.',
      from: { path: '^packages/ui/' },
      to: { path: '^packages/api-sdk/' },
    },
    {
      name: 'platform-no-domain-import',
      severity: 'error',
      comment: 'layers/platform/* must never reverse-depend on layers/domains/* or apps/*.',
      from: { path: '^layers/platform/' },
      to: { path: '^(?:layers/domains/|apps/)' },
    },
    {
      name: 'domains-strict-isolation',
      severity: 'error',
      comment: 'Domain layers must never directly import sibling domains; use @dokidoki/contracts or ExtensionPoints.',
      from: { path: '^layers/domains/([^/]+)/' },
      to: {
        path: '^layers/domains/(?!$1/)[^/]+/',
      },
    },
    {
      name: 'domains-no-app-import',
      severity: 'error',
      comment: 'layers/domains/* must never import from apps/*.',
      from: { path: '^layers/domains/' },
      to: { path: '^apps/' },
    },
    {
      name: 'no-direct-ui-primitives-outside-ui',
      severity: 'error',
      comment: 'Only packages/ui may import third-party dependencies encapsulated inside @dokidoki/ui.',
      from: { pathNot: '^packages/ui/' },
      to: {
        path: `(?:^|(?:^|/)node_modules/)(?:${uiEncapsulatedDeps})(?:/|$)`,
      },
    },
    {
      name: 'vue-directive-ripple-isolated-to-motion-ripple',
      severity: 'error',
      comment: 'Inside packages/ui, only src/motion-ripple/ may import vue-directive-ripple.',
      from: { path: '^packages/ui/', pathNot: '^packages/ui/src/motion-ripple/' },
      to: {
        path: '(?:^|(?:^|/)node_modules/)vue-directive-ripple(?:/|$)',
      },
    },
    {
      name: 'no-material-web-all-barrel',
      severity: 'error',
      comment: 'Never import @material/web/all.js; register components individually on demand.',
      from: {},
      to: { path: '@material/web/all' },
    },
  ],
  options: {
    doNotFollow: {
      path: ['node_modules', '\\.nuxt', '\\.output', 'dist'],
    },
    exclude: {
      path: ['\\.nuxt', '\\.output', 'dist', 'generated/openapi\\.d\\.ts'],
    },
    tsPreCompilationDeps: true,
    enhancedResolveOptions: {
      extensions: ['.ts', '.mts', '.js', '.mjs', '.vue', '.json'],
    },
  },
}
