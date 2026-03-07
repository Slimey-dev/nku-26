import type { Config } from "tailwindcss";

export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        background: "#FAF6F0",
        skin: {
          light: "#FAF6F0",
          DEFAULT: "#F5EBE1",
          dark: "#EACFBA",
        },
        accent: {
          light: "#5B7A61",
          DEFAULT: "#3A5A40",
          dark: "#28402D",
        },
        text: {
          primary: "#2C2A29",
          muted: "#5F5C5A",
        },
      },
      fontFamily: {
        sans: ["Geist", "Inter", "sans-serif"],
        serif: ['"Playfair Display"', "serif"],
      },
    },
  },
  plugins: [],
} satisfies Config;
