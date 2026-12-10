import type { Config } from '@react-router/dev/config'

export default {
  // SPAモードでビルドし、成果物はGoのバイナリに埋め込んで配信する（docs/ARCHITECTURE.md）
  ssr: false,
} satisfies Config
