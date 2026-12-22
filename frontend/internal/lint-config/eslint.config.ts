import js from '@eslint/js'
import reactHooks from 'eslint-plugin-react-hooks'
import tseslint from 'typescript-eslint'

export default tseslint.config(
  {
    ignores: [
      '**/node_modules/**',
      '**/.output/**',
      '**/.nitro/**',
      '**/.tanstack/**',
      '**/dist/**',
      '**/generated/**',
      '**/routeTree.gen.ts',
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    plugins: {
      'react-hooks': reactHooks,
    },
    rules: {
      'react-hooks/rules-of-hooks': 'error',
      'react-hooks/exhaustive-deps': 'warn',
      '@typescript-eslint/no-explicit-any': 'off',
      '@typescript-eslint/no-unused-vars': [
        'warn',
        { argsIgnorePattern: '^_', varsIgnorePattern: '^_' },
      ],
      'no-undef': 'off',
    },
  },
  {
    files: ['packages/app-shell/**/*.{ts,tsx}', 'packages/domains/**/*.{ts,tsx}', 'apps/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['@base-ui/react', '@base-ui/react/*', 'motion', 'motion/*'],
              message: 'Consume UI & motion primitives exclusively through @dokidoki/design-system.',
            },
            {
              group: ['@material/web', '@material/web/*'],
              message: 'Shadow DOM @material/web elements are forbidden; use @dokidoki/design-system.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['packages/domains/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['@base-ui/react', '@base-ui/react/*', 'motion', 'motion/*'],
              message: 'Consume UI & motion primitives exclusively through @dokidoki/design-system.',
            },
            {
              group: ['next', 'next/*'],
              message: 'Domain packages must remain host-framework-agnostic.',
            },
          ],
        },
      ],
    },
  },
)
