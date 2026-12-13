# Changelog

## 0.7.0 — 2026-12-13

### Added

- `--name-text` on the keychain prototype.
- Keychain and fridge-magnet builds take `--badge-shape`, `--size-mm`, `--relief-height-mm`, and `--output-format`.
- Lamp build takes `--diameter-mm`, `--thickness-mm`, `--cut-amount-percent`, `--light-source-preset`, and `--output-format`.

### Changed

- The OpenAPI drift check names added and removed paths, create fields, and methods.

## 0.6.0 — 2026-12-12

### Added

- `--all` on `list` and `usage list` follows `has_more` and returns every remaining page.
- Create, wait, and stream wait retry HTTP 429 after the `Retry-After` delay.

## 0.5.0 — 2026-12-12

### Added

- Built-in `super-lowpoly` profile: Meshy T2 at 4,000 triangles, PBR, glb.
- Built-in `smart-topology` profile: Meshy T2.5 at 15,000 triangles, PBR, glb.
- Built-in `quad` profile: Meshy T3 Preview with quad topology at 7,500 quads, PBR, glb.
- `--topology` on `profile create` and `profile update`.

### Changed

- Point the `game-lowpoly` description at a Meshy 7.5 remesh of about 30,000 triangles. Its model and polycount are unchanged.
- Print the file list when the CI formatting check fails.

## 0.4.0 — 2026-12-12

### Changed

- Show each `create` command only the flags that endpoint accepts, including legacy aliases the CLI still translates.
- Pin the Meshy API v2 OpenAPI document and fail CI when its paths or create fields drift from that pin.
- Keep `--task-name` on Creative Lab, which accepts a task name. API v2 create bodies do not.

### Added

- `--pixel-type` for fidget-pixel prototypes (`person` or `other`).

## 0.3.0 — 2026-12-12

### Changed

- Migrate core Meshy endpoints to API v2 and its shared task routes; keep Creative Lab on its separate v1 API.
- Read v2 task creation and paginated list responses while retaining Creative Lab response support.
- Read previously tracked core tasks through v2, including tasks created on v1.

- Make `text-to-3d create` and `ez textured-3d` one-call workflows. Keep deprecated preview/refine commands for compatibility; EZ manifests and hooks now use one task ID.
- Separate geometry and texture models; supply Meshy 7 as the default texture model and pin built-in geometry profiles to Meshy 7.5.
- Scope profile defaults to each endpoint and request selected export formats explicitly.
- Translate supported legacy Retexture, image background, and Image-to-3D model options to v2.
- Preserve structured API error codes and respect polling `Retry-After` and wait deadlines.

### Fixed

- Stop sending Image-to-Image reference fields to other image endpoints.
- Discover v2 output assets, basic rig animations, and additional low-poly models without filename collisions.
- Preserve explicit zero-valued numeric options and report manifest write failures.
- Encode local model inputs consistently in resource and EZ workflows, including glTF MIME types.
- Reject incompatible inputs and removed Remesh/Rigging options before creating a task.

### Added

- Model Edit, Rigging Check, Video to Motion, and Relief resource commands, including local MP4/MOV/AVI inputs.
- Texture model/UV mode, automatic polycount, additional low-poly exports, thumbnail resolution, skeleton/finger, image background, split texture, and relief geometry flags.
- Usage source filtering for API, web, and Agent tasks; GPT Image 2.6 catalog entries.
- GitHub Actions checks formatting, race tests, `go vet`, golangci-lint 2.12.2, the binary build, and `nix flake check` on pull requests and pushes to master.
- Regression coverage for v2 requests, pagination, streaming errors, deadlines, old tracked tasks, and asset naming.

## 0.2.0 — 2026-10-28

- Expanded the legacy Meshy API surface, including printing, motion, Creative Lab, metadata, and usage commands.
