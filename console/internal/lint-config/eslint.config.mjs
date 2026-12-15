import fs from 'node:fs'
import { fileURLToPath } from 'node:url'
import js from '@eslint/js'
import pluginVue from 'eslint-plugin-vue'
import tseslint from 'typescript-eslint'

const consolePkg = JSON.parse(
  fs.readFileSync(fileURLToPath(new URL('../../package.json', import.meta.url)), 'utf8'),
)
const uiEncapsulatedPatterns = (consolePkg.uiEncapsulatedDependencies ?? []).flatMap(name => [
  name,
  `${name}/*`,
])

function isBinding(attr) {
  return attr.directive && attr.key.name.name === 'bind'
}

/**
 * Custom architectural ESLint plugin enforcing UI encapsulation and state boundaries.
 */
const dokidokiArchPlugin = {
  rules: {
    'no-native-controls': {
      meta: {
        type: 'problem',
        schema: [],
        messages: { useUi: 'Use a semantic control from ~/ui for this interaction.' },
      },
      create(context) {
        return context.sourceCode.parserServices.defineTemplateBodyVisitor({
          VElement(node) {
            const attribute = name => node.startTag.attributes.find(
              a => !a.directive && a.key.name === name,
            )?.value?.value
            const nativeControl = ['button', 'select', 'textarea', 'dialog', 'progress'].includes(node.rawName)
            const input = node.rawName === 'input' && !['file', 'hidden', 'color'].includes(attribute('type'))
            if (nativeControl || input || attribute('role') === 'button') {
              context.report({ node: node.startTag, messageId: 'useUi' })
            }
          },
        })
      },
    },
    'interactive-surface': {
      meta: {
        type: 'problem',
        schema: [],
        messages: {
          row: 'Provide row-action-label so the table exposes a named primary action.',
          card: 'Use href for navigation or interactive for an action on this surface.',
          iconName: 'Use DkIconButton with a localized label for an icon-only action.',
        },
      },
      create(context) {
        return context.sourceCode.parserServices.defineTemplateBodyVisitor({
          VElement(node) {
            const name = node.name.replaceAll('-', '').toLowerCase()
            if (!['dkbutton', 'dkdatatable', 'dkstatcard', 'dktonalrow', 'dkelevatedcard'].includes(name)) return
            const attrs = node.startTag.attributes
            if (attrs.some(attr => isBinding(attr) && !attr.key.argument)) return
            const hasProp = prop => attrs.some(attr => {
              const key = isBinding(attr) ? attr.key.argument?.name : !attr.directive && attr.key.name
              return typeof key === 'string' && key.replaceAll('-', '').toLowerCase() === prop
            })
            const listens = event => attrs.some(attr => attr.directive && attr.key.name.name === 'on'
              && attr.key.argument?.name?.replaceAll('-', '').toLowerCase() === event)
            if (name === 'dkbutton') {
              const empty = node.children.every(child => child.type === 'VText' && !child.value.trim())
              if (empty && hasProp('icon') && !['arialabel', 'arialabelledby', 'title'].some(hasProp)) {
                context.report({ node: node.startTag, messageId: 'iconName' })
              }
            } else if (name === 'dkdatatable') {
              if (listens('rowclick') && !hasProp('rowactionlabel')) {
                context.report({ node: node.startTag, messageId: 'row' })
              }
            } else if (listens('click') && !hasProp('interactive') && !hasProp('href')) {
              context.report({ node: node.startTag, messageId: 'card' })
            }
          },
        })
      },
    },
    'no-raw-md-elements': {
      meta: {
        type: 'problem',
        docs: {
          description: 'Disallow legacy <md-*> custom elements anywhere in the workspace.',
        },
        schema: [],
      },
      create(context) {
        const services = context.sourceCode.parserServices
        if (!services || typeof services.defineTemplateBodyVisitor !== 'function') return {}
        return services.defineTemplateBodyVisitor({
          VElement(node) {
            if (typeof node.rawName === 'string' && node.rawName.toLowerCase().startsWith('md-')) {
              context.report({
                node,
                message: `Legacy <${node.rawName}> Web Component is forbidden; use unified Vue + Reka UI primitives inside ~/ui.`,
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
          description: 'Disallow importing ~/sdk inside stores/ (server cache belongs in TanStack Query).',
        },
        schema: [],
      },
      create(context) {
        const filename = context.filename.replaceAll('\\', '/')
        if (!filename.includes('/stores/')) return {}
        return {
          ImportDeclaration(node) {
            const val = String(node.source.value)
            if (
              val === '~/sdk'
              || val.startsWith('~/sdk/')
              || val === '@dokidoki/api-sdk'
              || val.startsWith('@dokidoki/api-sdk/')
            ) {
              context.report({
                node,
                message: 'Pinia stores must hold ephemeral client UI state only; move API queries to composables via @tanstack/vue-query.',
              })
            }
          },
        }
      },
    },
    'no-raw-ripple-in-consumers': {
      meta: {
        type: 'problem',
        docs: {
          description: 'Disallow raw v-ripple directives and internal press/surface classes outside ~/ui.',
        },
        schema: [],
      },
      create(context) {
        const scriptVisitor = {
          ImportDeclaration(node) {
            const src = String(node.source.value)
            if (src !== '~/ui' && !src.startsWith('~/ui/') && src !== '@dokidoki/ui') return
            for (const spec of node.specifiers) {
              if (spec.type === 'ImportSpecifier' && spec.imported.type === 'Identifier' && spec.imported.name === 'vRipple') {
                context.report({
                  node: spec,
                  message: 'Do not import vRipple in app/, platform/, or domains/; consume governed interactive primitives (DkButton, DkNavItem, DkVerticalTabs, DkQueueItem, DkOptionCard) from ~/ui.',
                })
              }
            }
          },
        }
        const services = context.sourceCode.parserServices
        if (!services || typeof services.defineTemplateBodyVisitor !== 'function') {
          return scriptVisitor
        }
        const rawPhysicsClassRe = /\b(dk-action-surface|dk-press-actuator|dk-press-row|dk-press-nav|dk-nav-surface)\b/
        return services.defineTemplateBodyVisitor(
          {
            VAttribute(node) {
              if (node.directive && node.key.name.name === 'ripple') {
                context.report({
                  node,
                  message: 'Raw v-ripple outside ui/ is forbidden; consume governed ~/ui interactive components.',
                })
              }
              if (!node.directive && node.key.name === 'class' && node.value?.value && rawPhysicsClassRe.test(node.value.value)) {
                context.report({
                  node,
                  message: 'Internal tactile physics class outside ui/ is forbidden; consume governed ~/ui interactive components.',
                })
              }
            },
          },
          scriptVisitor,
        )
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
          patterns: [
            {
              group: ['@material/web', '@material/web/*'],
              message: 'Do not import @material/web; ~/ui uses unified Vue + Reka UI primitives without Shadow DOM custom elements.',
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
    files: ['app/**/*.vue', 'platform/**/*.vue', 'domains/**/*.vue'],
    rules: {
      'dokidoki-arch/no-native-controls': 'error',
      'dokidoki-arch/interactive-surface': 'error',
      'dokidoki-arch/no-raw-ripple-in-consumers': 'error',
    },
  },
  {
    files: ['app/**/*.{ts,vue}', 'server/**/*.ts', 'sdk/**/*.ts', 'platform/**/*.{ts,vue}', 'domains/**/*.{ts,vue}'],
    rules: {
      'dokidoki-arch/no-raw-ripple-in-consumers': 'error',
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: uiEncapsulatedPatterns,
              message: 'Consume UI primitives exclusively through ~/ui semantic components.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['platform/**/*.{ts,vue}', 'domains/**/*.{ts,vue}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: uiEncapsulatedPatterns,
              message: 'Consume UI primitives exclusively through ~/ui semantic components.',
            },
            {
              group: ['~/domains/*', '~/domains/*/**', '**/domains/*/**'],
              message: 'Cross-domain and platform->domain imports are forbidden; use ~/sdk contracts or ~/platform/shell extension slots.',
            },
          ],
        },
      ],
    },
  },
)
