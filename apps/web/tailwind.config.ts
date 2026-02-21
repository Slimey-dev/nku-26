import type { Config } from 'tailwindcss'

export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        background: '#f7f7f2',
        foreground: '#1f2937',
        accent: '#0f766e'
      }
    }
  },
  plugins: []
} satisfies Config
