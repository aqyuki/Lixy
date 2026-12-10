import { defineConfig } from 'oxfmt'

export default defineConfig({
  semi: false,
  singleQuote: true,
  sortImports: true,
  sortTailwindcss: {
    stylesheet: './frontend/packages/ui/src/styles/globals.css',
    functions: ['cn', 'cva'],
  },
})
