import js from '@eslint/js'
import pluginVue from 'eslint-plugin-vue'
import tseslint from 'typescript-eslint'

/**
 * Custom architectural ESLint plugin enforcing UI encapsulation and state boundaries.
 */
const dokidokiArchPlugin = {
  rules: {
    'no-raw-md-elements': {
      meta: {
        type: 'problem',
        docs: {
          description: 'Disallow naked <md-*> tags outside packages/ui.',
        },
        schema: [],
      },
      create(context) {
        const filename = context.filename.replaceAll('\\', '/')
        if (filename.includes('/packages/ui/')) return {}
        const services = context.sourceCode.parserServices
        if (!services || typeof services.defineTemplateBodyVisitor !== 'function') return {}
        return services.defineTemplateBodyVisitor({
          VElement(node) {
            if (typeof node.rawName === 'string' && node.rawName.toLowerCase().startsWith('md-')) {
              context.report({
                node,
                message: `Raw <${node.rawName}> element is forbidden outside packages/ui; use @dokidoki/ui semantic Dk* components.`,
              })
            }
          },
        })
      },
    },
    'no-api-in-stores': {
      meta: {
        type: 'problem',
        docs: {
          description: 'Disallow importing @dokidoki/api-sdk inside stores/ (server cache belongs in TanStack Query).',
        },
        schema: [],
      },
      create(context) {
        const filename = context.filename.replaceAll('\\', '/')
        if (!filename.includes('/stores/')) return {}
        return {
          ImportDeclaration(node) {
            const val = String(node.source.value)
            if (val === '@dokidoki/api-sdk' || val.startsWith('@dokidoki/api-sdk/')) {
              context.report({
                node,
                message: 'Pinia stores must hold ephemeral client UI state only; move API queries to composables via @tanstack/vue-query.',
              })
            }
          },
        }
      },
    },
  },
}

export default tseslint.config(
  {
    ignores: [
      '**/node_modules/**',
      '**/.nuxt/**',
      '**/.output/**',
      '**/dist/**',
      '**/generated/**',
      '**/*.cjs',
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...pluginVue.configs['flat/recommended'],
  {
    files: ['**/*.vue'],
    languageOptions: {
      parserOptions: {
        parser: tseslint.parser,
        extraFileExtensions: ['.vue'],
      },
    },
  },
  {
    plugins: {
      'dokidoki-arch': dokidokiArchPlugin,
    },
    rules: {
      'dokidoki-arch/no-raw-md-elements': 'error',
      'dokidoki-arch/no-api-in-stores': 'error',
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: '@material/web/all.js',
              message: 'Do not import @material/web/all.js; register individual components lazily inside packages/ui/material-adapter/.',
            },
            {
              name: '@material/web/all',
              message: 'Do not import @material/web/all; register individual components lazily inside packages/ui/material-adapter/.',
            },
          ],
        },
      ],
      'vue/multi-word-component-names': 'off',
      'vue/require-default-prop': 'off',
      'vue/attributes-order': 'off',
      'vue/no-deprecated-slot-attribute': 'off',
      'vue/max-attributes-per-line': 'off',
      'vue/singleline-html-element-content-newline': 'off',
      'vue/html-self-closing': 'off',
      '@typescript-eslint/no-explicit-any': 'off',
      '@typescript-eslint/no-unused-vars': ['warn', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }],
      'no-undef': 'off',
    },
  },
  {
    files: ['apps/**/*.{ts,vue}', 'layers/**/*.{ts,vue}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['@material/web', '@material/web/*', 'reka-ui', 'reka-ui/*', '@tanstack/vue-table', '@tanstack/vue-virtual'],
              message: 'Consume UI primitives exclusively through @dokidoki/ui semantic components.',
            },
            {
              group: ['**/layers/domains/*/**'],
              message: 'Cross-domain relative imports are forbidden; use @dokidoki/contracts or ExtensionPoints.',
            },
          ],
        },
      ],
    },
  },
)
