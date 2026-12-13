# meshy

CLI for the [Meshy](https://www.meshy.ai) REST API (`https://api.meshy.ai`). Core commands use **API v2**; Creative Lab uses its separate v1 endpoints. See [CHANGELOG.md](CHANGELOG.md) for releases.

Three layers:

1. **Resources** — thin 1:1 API surface (`text-to-3d`, `image-to-3d`, `retexture`, …)
2. **Profiles** — named default bundles (`--profile game-hero`)
3. **`ez` workflows** — multi-step jobs with sane naming, tags, and downloads

## Install

Requires [Nix](https://nixos.org/download/) with flakes (`experimental-features = nix-command flakes`).

### From a blank machine (GitHub flake)

```bash
# One-shot
nix run github:crertel/meshy-cli -- --help
nix run github:crertel/meshy-cli -- version

# Temporary shell with meshy on PATH
nix shell github:crertel/meshy-cli

# Install into your user profile
nix profile install github:crertel/meshy-cli
meshy --help
```

Arguments after `--` go to the program:

```bash
nix run github:crertel/meshy-cli -- ez textured-3d --prompt "a mug" -o ./out/mug
```

### From a local checkout

```bash
git clone https://github.com/crertel/meshy-cli
cd meshy-cli

nix build                 # → ./result/bin/meshy
nix run                   # run default app
nix profile install .     # install this checkout
nix flake check           # build package as a check
nix develop               # dev shell (built meshy + Go tooling)
```

Layout:

| File | Role |
|------|------|
| `package.nix` | Derivation (`buildGoModule`); usable via `callPackage` |
| `flake.nix` | Overlay, packages, apps, checks, devShell |

### Consume from another flake

```nix
{
  inputs.meshy-cli.url = "github:crertel/meshy-cli";

  # Option A: packages
  # packages = [ meshy-cli.packages.${system}.meshy ];

  # Option B: overlay → pkgs.meshy
  # nixpkgs.overlays = [ meshy-cli.overlays.default ];
}
```

### Without Nix

```bash
go install github.com/crertel/meshy-cli/cmd/meshy@latest
# or from a checkout:
go build -o meshy ./cmd/meshy
```

## Auth

Precedence: **flag → env → SQLite config**.

```bash
export MESHY_API_KEY=msy_...
# or
meshy config set api_key msy_...
meshy balance get
```

Default DB: `~/.config/meshy/meshy.db` (`--db` / `MESHY_DB`).

## Quick path: `ez`

```bash
# Text → textured model in one task → download
meshy ez textured-3d \
  --prompt "beefcake minotaur" \
  --profile game-hero \
  --name minotaur \
  -o ./models/minotaur

# Image → textured mesh (local file or URL)
meshy ez image-to-3d --image ./photo.png --profile game-lowpoly -o ./out/hero

# Multi-view images
meshy ez multi-image-to-3d --image-files front.png,side.png,back.png -o ./out/multi

# Image-to-image (2D transform)
meshy ez image-to-image --image ref.png --prompt "cyberpunk style" -o ./out/i2i

# Post-process existing Meshy tasks
meshy ez retexture --input-task-id <id> --texture-prompt "gold armor" -o ./out/rt
meshy ez remesh --input-task-id <id> --target-polycount 30000 -o ./out/rm

# Print helpers
meshy ez print-analyze --input-task-id <id>
meshy ez print-repair --input-task-id <id> -o ./out/print

# Hooks (repeatable). Trailing & detaches GUI apps so the CLI can exit.
meshy ez image-to-3d --image ./photo.png -o ./out/hero \
  --post 'xviewer {{glb}} &'

meshy ez profiles   # list built-in + user profiles
```

**Output:** `-o` / `--output` sets the directory (default `./out/<name>`; created if missing).
Files use a clean prefix (`minotaur-model.glb`); `manifest.json` records ids, profile, and paths.

**Hooks:** `--pre` runs before API work; `--post` after success with **cwd = output dir**.
Both use `sh -c`.

| Style | Examples |
|-------|----------|
| Env | `$MESHY_OUT_DIR`, `$MESHY_NAME`, `$MESHY_GLB`, `$MESHY_TASK_ID`, `$MESHY_MANIFEST`, `$MESHY_PREVIEW_ID`, `$MESHY_REFINE_ID`, `$MESHY_FILE_BASE_COLOR`, … |
| Placeholders | `{{out}}`, `{{name}}`, `{{glb}}`, `{{task_id}}`, `{{manifest}}`, `{{preview_id}}`, `{{refine_id}}`, `{{base_color}}`, … |

Create and resource commands also support `--pre` / `--post`.

## Profiles

Global flag (applies to create / download / ez):

| Built-in | Intent |
|----------|--------|
| `game-lowpoly` | Remesh to ~30k triangles on meshy-7.5, glb |
| `super-lowpoly` | Meshy T2 at 4k triangles, PBR, glb |
| `smart-topology` | Meshy T2.5 at 15k triangles, PBR, glb |
| `quad` | Meshy T3 Preview quad mesh at 7.5k quads, PBR, glb |
| `game-hero` | Medium poly, PBR, glb |
| `cinema` | Higher poly, glb+fbx + loose PBR maps |
| `print` | stl+glb bias |
| `fast` | Minimal defaults, glb |

```bash
meshy --profile cinema text-to-3d create --prompt "…" --sync
```

**User profiles (CRUD, SQLite):**

```bash
meshy profile list
meshy profile show game-hero
meshy profile create my-game --from game-lowpoly --target-polycount 15000 --description "mobile"
meshy profile update my-game --download-formats glb,fbx --textures
meshy profile delete my-game
meshy --profile my-game ez textured-3d --prompt "…"
```

User profiles with the same name **shadow** built-ins. Deleting the user row restores the built-in.
Built-ins cannot be deleted. Explicit flags always win over the profile.

## Create flags

Every resource `create` accepts convenience flags mapped to Meshy JSON fields
(plus `--body` / `--body-file` for anything else). Flags only send values when set; profile defaults and the default texture model are added where the endpoint accepts them. The API rejects unknown or inapplicable fields. Explicit flags override JSON and profile defaults.

Common examples:

```bash
meshy image-to-3d create \
  --image-file ./photo.png \
  --ai-model latest \
  --should-texture --enable-pbr \
  --should-remesh --target-polycount 50000 \
  --pose-mode a-pose \
  --target-formats glb,fbx \
  --texture-resolution 4k \
  --auto-size --origin-at bottom \
  --sync --download -o ./out

meshy retexture create \
  --input-task-id <id> \
  --texture-prompt "gold armor" \
  --uv-mode preserve --enable-pbr \
  --sync --download

meshy animation create \
  --rig-task-id <id> \
  --action-id 92 \
  --post-process-operation change_fps \
  --post-process-fps 24 \
  --sync

meshy print multi-color create --input-task-id <id> --max-colors 8 --style realistic --printer-brand bambu --sync --download

meshy print split create --input-task-id <id> --mode by_parts --prompt "head, torso" --connectors --layout on_plate

meshy text-to-motion create --prompt "a character waving" --duration 3 --mode swift --sync

meshy rigging create --input-task-id <id> --animation-type quadruped --height-meters 0.4

meshy animation create --rig-task-id <id> --action-ids 10,25,92
meshy animation create --rig-task-id <id> --motion-task-id <text-to-motion-id>

meshy image-to-3d create --image-file ./a.png --geometry-resolution 2k --ai-model meshy-7.1
meshy image-to-3d create --image-file ./a.png --ai-model meshy-t2.5 --target-polycount 8000

meshy creative-lab keycap build create --input-task-id <id> --candidate-id <candidate>
meshy creative-lab keychain prototype create --image-file ./pet.png --name-text Luna
meshy creative-lab keychain build create --input-task-id <id> --badge-shape circle --size-mm 40 --relief-height-mm 2.5 --output-format glb
meshy creative-lab lamp build create --input-task-id <id> --diameter-mm 120 --thickness-mm 2 --cut-amount-percent 30 --light-source-preset bambu_mh001_60mm --output-format stl
meshy creative-lab fidget-pixel build create --input-task-id <id> --shape hex --grid-size 16 --output-format 3mf
meshy creative-lab fidget-collapsible create --image-file ./photo.png --sync --download

meshy --metadata user=alex@example.com --metadata team=fab image-to-3d create --image-file ./a.png
```

`latest` on 3D generation resolves to `meshy-7.5` as of December 8, 2026. `game-lowpoly`, `game-hero`, `cinema`, `print`, and `fast` pin `meshy-7.5`. `super-lowpoly` pins `meshy-t2` at 4,000 triangles. `smart-topology` pins `meshy-t2.5` at 15,000 triangles. `quad` pins `meshy-t3-preview` with quad topology at 7,500 quads. Multi-Image to 3D accepts only standard geometry models, so on that endpoint the CLI leaves those profile models off and still applies texture, PBR, polycount, and topology when the endpoint accepts them. Geometry and texture models are separate: use `--texture-model meshy-7`, `meshy-n1`, or `meshy-6-lite` where supported. The CLI supplies `meshy-7` when a textured request has no texture model. `meshy-7` geometry retires December 31, 2026; its texture model remains available. `meshy-5`, `meshy-t1`, and `model_type: lowpoly` are retired.

`--name` is the download filename prefix. Creative Lab accepts a task name with `--task-name`. API v2 create bodies do not.

Removed v1 fields such as `ultra_mode`, `hd_texture`, `symmetry_mode`, `art_style`, and `is_a_t_pose` are rejected by v2. Use `geometry_resolution`, `texture_resolution`, and `pose_mode` where appropriate. Rigging uses textures embedded in the model; omit `texture_image_url`.

Local paths work for images and models where the API accepts a URL or data URI
(`--image-url`, `--image-file`, `--image-urls`, `--model-url`, …).

## Resources & async verbs

```text
create [--sync|--wait] [--download] [--stream] [--format glb,fbx] [--textures]
get | list | delete | wait [--stream] | stream | assets | download
```

```bash
meshy text-to-3d create --prompt "a mug" --sync
meshy text-to-3d create --prompt "a mug" --texture-model meshy-7 --enable-pbr --sync --download

# Wait: poll (default) or SSE stream
meshy image-to-3d wait <id>
meshy image-to-3d wait <id> --stream
meshy image-to-3d stream <id>
meshy --stream image-to-3d create --image-file ./a.png --sync   # prefer SSE globally

meshy text-to-3d assets <id>
meshy text-to-3d download <id>                    # default: glb
meshy text-to-3d download <id> --format glb,fbx
meshy text-to-3d download <id> --format glb --textures
meshy text-to-3d download <id> --all -o ./out
```

Resource families:

| Group | Commands |
|-------|----------|
| generation | `text-to-3d`, `image-to-3d`, `multi-image-to-3d`, `relief` |
| postprocess | `remesh`, `convert`, `resize`, `uv-unwrap`, `model-edit`, `retexture`, `rigging`, `rigging-check`, `animation`, `text-to-motion`, `video-to-motion` |
| image | `text-to-image`, `image-to-image` |
| print | `print multi-color`, `print analyze`, `print repair`, `print split` |
| creative-lab | `creative-lab <product> prototype\|build`; `fidget-collapsible` is a single stage |
| account | `balance`, `usage list` |

Creative Lab products: `keychain`, `fridge-magnet`, `figure`, `vinyl-figure`, `brick-figure`, `lamp`, `keycap`, `fidget-pixel`, `fidget-collapsible`.

Notes:

- All core task verbs use `/openapi/v2/tasks`; resource lists supply the correct task-type filter. JSON lists return `{ "data": [...], "has_more": true|false }`. Creative Lab lists remain arrays.
- `tasks list` is the local session/tag history; `<resource> list` queries Meshy. `tasks check` reads old tracked v1 tasks through v2.
- `list --sort` sends `sort_by` (default on the API is `-created_at`). `list --all` and `usage list --all` follow `has_more` from `--page` through the last page.
- Asset discovery covers v2 `output`, Creative Lab results, images, motion clips, and PBR maps. Additional low-poly models have names such as `low_poly_glb`; `--format glb` downloads both GLBs, while `--format low_poly_glb` selects only the low-poly version. Multi-material textures retain distinct filenames.

## Image models / animation library

```bash
meshy text-to-image models
meshy animation library
meshy animation library --category Fighting --search walk
meshy usage list --start 2026-08-01T00:00:00Z --endpoint image-to-3d,text-to-3d-refine
```

Image `ai_model` values: `nano-banana`, `nano-banana-2`, `nano-banana-2-lite`, `nano-banana-pro`, `gpt-image-2`, `gpt-image-2-5-flare`, `gpt-image-2-5-sunburst`, `gpt-image-2-6-flare`, `gpt-image-2-6-sunburst`.

The animation catalog is `GET /openapi/v2/animations/library` and requires an API key.

## New generation and processing options

```bash
# Quad geometry with an automatically chosen face count
meshy image-to-3d create --image-file photo.png \
  --ai-model meshy-t3-preview --auto-polycount --texture-model meshy-7 --sync --download

# Detailed model plus a separate low-poly model
meshy image-to-3d create --image-file photo.png --ai-model meshy-7.5 \
  --add-low-poly --low-poly-detail high --low-poly-target-formats obj,fbx --sync --download

meshy model-edit create --input-task-id <id> --prompt "make the ears longer" --selection-face-indices 0,12,25
meshy rigging-check create --input-task-id <id> --sync
meshy rigging create --input-task-id <id> --skeleton-template ue5_mannequin --include-fingers --sync
meshy video-to-motion create --video-file ./walk.mp4 --sync --download
meshy relief create --image-file photo.png --variant high --size-mm 100 --color-mapping --sync --download
meshy print split create --input-task-id <id> --keep-texture --sync --download
meshy usage list --sources api,web,agent
```

Relief also supports carving depth/mode, base thickness/removal, bend angle/axis/mode, mesh resolution, and depth-map-only output with `--should-generate-model=false`. Video inputs accept local MP4, MOV, or AVI files, public URLs, and data URIs.

## Migrating from 0.2

- `text-to-3d create` and `ez textured-3d` create geometry and texture in one task. EZ manifests use `task_id`; hooks should use `MESHY_TASK_ID` or `{{task_id}}` instead of preview/refine IDs.
- Deprecated `create-preview` and `create-refine` commands remain available until Meshy retires that workflow on March 15, 2027. They read results through the v2 task routes.
- Retexture's old `--text-style-prompt`, `--image-style-url`, `--ai-model`, and `--enable-original-uv` options translate to v2 fields. Prefer `--texture-prompt`, `--texture-image-url`, `--texture-model`, and `--uv-mode`.
- Image-to-3D's legacy `--model-type smart-topology` selects Meshy T2.5 if no model is given. Prefer `--profile smart-topology` or `--ai-model meshy-t2.5`.
- Image generation defaults to a transparent background. Use `--background opaque` to retain a scene; the old `--remove-background=false` also translates to this.
- Remesh no longer converts formats or resizes models as side effects. Use `convert` or `resize`.
- Image-to-3D, Multi-Image-to-3D, and Retexture default to GLB only. Profiles and create-time `--format` requests populate `target_formats`; explicit `--target-formats` wins.
- API v2 changes default rigging skeletons to Mixamo and changes printing size behavior. See Meshy's [migration guide](https://docs.meshy.ai/en/api/migrate-to-v2) before relying on the previous bone names, units, or print dimensions.

## Sessions & tags

```bash
meshy session open my-batch
meshy --session my-batch --tag hero image-to-3d create --image-file ./a.png --sync
meshy tasks list --session my-batch
meshy tasks check --session my-batch
```

## Global flags

| Flag | Purpose |
|------|---------|
| `--api-key` | Meshy API key |
| `--base-url` | API base (default `https://api.meshy.ai`) |
| `--db` | SQLite path |
| `--profile` | Built-in or user profile |
| `--session` / `--tag` | Local tracking |
| `--metadata` | `X-Meshy-Metadata` `key=value` on create (Studio/Enterprise; ignored by Creative Lab) |
| `--stream` | Prefer SSE wait over polling |
| `--poll-interval` / `--wait-timeout` | Wait tuning |
| `--json` / `--quiet` | Output control |

## Develop / test

```bash
nix develop
go test ./...
go build -o meshy ./cmd/meshy
```

API reference: [docs.meshy.ai](https://docs.meshy.ai).
