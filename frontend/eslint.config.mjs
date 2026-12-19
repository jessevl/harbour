/**
 * @file eslint.config.mjs
 * @description ESLint flat config: typescript-eslint recommended plus React hooks; `any` and ts-ignore are errors.
 *
 * No rule is relaxed: AGENTS.md forbids `any`, and hooks rules stay on. Frameer is the only source of the shared UI
 * modules: importing one of the old app paths is an error (see no-restricted-imports). The native <select> is banned.
 */
import js from '@eslint/js';
import globals from 'globals';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import tseslint from 'typescript-eslint';

/** Modules that come from Frameer (`@frameer/...`) and must not get a copy in the app. */
const FRAMEER_OWNED = [
  'lib/colors',
  'lib/design-system',
  'lib/errors',
  'lib/haptics',
  'lib/iconUtils',
  'stores/confirmStore',
  'hooks/useAutoSave',
  'hooks/useClickOutside',
  'hooks/useHydration',
  'hooks/useLongPress',
  'hooks/useMobileDetection',
  'components/common/ConfirmModal',
  'components/common/ErrorBoundary',
  'components/common/Icons',
  'components/ui',
  'api/authStorage',
];

export default tseslint.config(
  { ignores: ['dist', 'coverage', 'playwright-report', 'test-results', '.e2e-data*', 'frameer', 'src/routeTree.gen.ts', 'src/generated'] },
  {
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    files: ['**/*.{ts,tsx}'],
    languageOptions: {
      ecmaVersion: 2022,
      globals: globals.browser,
    },
    plugins: {
      'react-hooks': reactHooks,
      'react-refresh': reactRefresh,
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      'react-refresh/only-export-components': 'warn',
      '@typescript-eslint/ban-ts-comment': 'error',
      '@typescript-eslint/no-explicit-any': 'error',
      '@typescript-eslint/no-non-null-assertion': 'error',
      // The native <select> cannot be themed and opens an OS popup on phones; the Frameer Select replaces it.
      'no-restricted-syntax': [
        'error',
        {
          selector: "JSXOpeningElement[name.name='select'], JSXOpeningElement[name.name='optgroup']",
          message: 'Use the Select from @frameer/components instead of a native <select>.',
        },
        { selector: 'ExportDefaultDeclaration', message: 'Use named exports (AGENTS.md).' },
      ],
      'no-restricted-imports': [
        'error',
        {
          paths: [{ name: 'lucide-react', message: 'Icons come from LineIcon (Frameer, with the Harbour icons registered) or @/ui/icons; only Frameer imports lucide-react.' }],
          patterns: [
            {
              // Imports of the app's own files: through the alias, or relative.
              regex: `^(@/|\\.{1,2}/).*(${FRAMEER_OWNED.join('|')})(/.*)?$`,
              message: 'This module lives in Frameer. Import it from @frameer/... instead of keeping a copy in the app.',
            },
          ],
        },
      ],
    },
  },
  {
    // Route files and config files are where tools require default exports.
    files: ['src/routes/**', '*.config.ts', '*.config.mjs'],
    rules: {
      'no-restricted-syntax': [
        'error',
        {
          selector: "JSXOpeningElement[name.name='select'], JSXOpeningElement[name.name='optgroup']",
          message: 'Use the Select from @frameer/components instead of a native <select>.',
        },
      ],
    },
  },
);
