# AGENTS.md (apps/web)

## Scope
Instructions for changes under `apps/web`.

## Stack
- React + Vite + TypeScript
- TanStack Query + TanStack Router
- Tailwind + shadcn-style setup baseline
- Package manager: pnpm

## Rules
- Keep app bootstrapping in `src/main.tsx` simple and typed.
- Preserve router + query client initialization pattern.
- Prefer minimal hackathon UX changes over heavy architecture.

## Commands
- Install deps:
  - `cd apps/web && pnpm install`
- Dev server:
  - `cd apps/web && pnpm dev --host`
- Test (optional until test files exist):
  - `cd apps/web && pnpm test -- --runInBand || true`

## Key Files
- App entry: `src/main.tsx`
- Global styles: `src/index.css`
- Tooling: `vite.config.ts`, `tailwind.config.ts`, `tsconfig.json`
