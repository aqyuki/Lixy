import { defineConfig } from 'oxlint'

export default defineConfig({
  plugins: ['eslint', 'typescript', 'unicorn', 'oxc', 'import', 'react', 'jsx-a11y'],
  categories: {
    correctness: 'error',
    suspicious: 'warn',
  },
  rules: {
    // 新しいJSX変換を使うため、Reactをスコープへimportしなくてよい
    'react/react-in-jsx-scope': 'off',
    // CSSは副作用のためだけにimportする
    'import/no-unassigned-import': ['warn', { allow: ['**/*.css'] }],
  },
  options: {
    typeAware: true,
    typeCheck: true,
  },
  ignorePatterns: ['**/build/**', '**/.react-router/**', 'api/generated/**'],
})
