# 0002 — Injection Overwrites `src/generated/` (Six Mount Points)

## Status

Accepted (records current state)

## Context

The handler's core job is to turn N SDK source archives plus the read-only
frontend template into one compilable frontend. The contract defines the
generated modules and their host consumers (MC-Contract
`docs/dev/HRPAuth/sdk-package.md`, "Generated Frontend Contract").

## Decision

Every build performs a **full, non-incremental injection**:

1. The template directory is copied in full into a fresh work directory
   (`internal/inject/copy.go::CopyTemplate`). `node_modules` is deliberately copied
   too (`internal/inject/copy.go::copyExcluded` — see 0003).
2. Each SDK archive is extracted to
   `work_dir/src/generated/services/<name>/` after removing any previous
   directory for that name (`internal/inject/inject.go::Inject`), i.e. all SDK
   packages are re-injected on every build.
3. Archive extraction rejects path traversal, absolute paths, symlinks, and
   hardlinks (`internal/inject/extract.go::sanitizeArchivePath`,
   `internal/inject/extract.go::extractTarGz`, `internal/inject/extract.go::extractZip`).
4. Host-relative imports inside SDK sources are rewritten so files outside
   the package that live in the host `src/` tree resolve
   (`internal/inject/rewrite.go::RewriteHostImports`, commit `21c6891`).
5. Each package's `manifest.json` is validated against schema version 1
   (`internal/inject/manifest.go::ValidateManifest`).
6. All `manifest.dependencies` are merged into the work directory's
   `package.json`; template dependencies fill the rest
   (`internal/inject/inject.go::writePackageJSON`).
7. Seven glue files are (re)generated under `src/generated/`
   (`internal/inject/generate.go::writeSDKRoutes` and six sibling `writeSDK*` writers):

| Generated file | Host mount point (consumer) |
|---|---|
| `sdk-routes.tsx` | `App.tsx` route tree |
| `sdk-navbar.tsx` | `Navbar.tsx` |
| `sdk-dashboard.tsx` | `Dashboard.tsx` |
| `sdk-critical-operations.ts` | `AccountSecurity.tsx` |
| `sdk-profile-cards.tsx` | `Profile.tsx` |
| `sdk-contributions.tsx` | `SdkContributions.tsx` (surface-based renderer) |
| `sdk-manifest.ts` | diagnostics/metadata (not a mount point) |

The six mount points are the six host components above; `sdk-manifest.ts`
is metadata only. This matches the contract table (MC-Contract
`docs/dev/HRPAuth/sdk-package.md`, "Generated Frontend Contract"). Type
contracts come from `src/types/generated-sdk.ts` in the template repo
(CoreMatch/Armorial-WebUI; verified present in the local checkout named
`Armorial-WebUI`).

## Consequences

- Hand-editing anything under `src/generated/` in the template is pointless:
  the files are overwritten on every build.
- An empty SDK list still produces a build: all seven files are generated with
  empty arrays (commit `7461931`).
- New contribution surfaces require changes in both the handler (validation
  and generated registry) and the template (surface renderer), plus a contract
  update. Adding another provider for an existing surface only requires a new
  manifest contribution.
- The handler and Armorial upload validation both accept a package when at least
  one of `routes` / `profile_cards` / `contributions` is non-empty.

## Evidence

- `internal/inject/inject.go::Inject` — full injection flow.
- `internal/inject/generate.go::writeSDKRoutes` (+6 sibling `writeSDK*` writers) — the seven writers and file names.
- `internal/inject/copy.go::copyExcluded` — copy exclusion set (no `node_modules`).
- `internal/inject/extract.go::sanitizeArchivePath` — archive path sanitization.
- `internal/inject/rewrite.go::RewriteHostImports` — host import rewriting.
- Commits: `21c6891` (host import rewriting), `dc0926e` (profile cards), `958961c` (critical operations), `7461931` (empty list handling), `917950e` (flexible menu/dashboard entries).
- Contract: MC-Contract `docs/dev/HRPAuth/sdk-package.md`, Generated Frontend Contract table.
