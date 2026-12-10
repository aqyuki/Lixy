import { defineConfig } from 'oxfmt'

export default defineConfig({
  semi: false,
  singleQuote: true,
  sortImports: true,
  sortTailwindcss: {
    stylesheet: './frontend/packages/ui/src/styles/globals.css',
    functions: ['cn', 'cva'],
  },
  // `declscope skill install` で配置するスキル。手で整形すると配布元と差分が出るため対象外にする
  ignorePatterns: ['.agents/skills/declscope-*/**', '.claude/skills/declscope-*/**'],
})
