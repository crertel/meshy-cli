package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/crertel/meshy-cli/internal/api"
	"github.com/spf13/cobra"
)

func (app *App) resourceCmd(res api.Resource) *cobra.Command {
	cmd := &cobra.Command{
		Use:   res.Name,
		Short: res.Description,
		Long: fmt.Sprintf(`%s

API path: %s
Workflow: create [--sync] → get | assets | wait | download
Statuses: PENDING → IN_PROGRESS → SUCCEEDED | FAILED | CANCELED

Use --sync (or --wait) on create to block until the job finishes.
Use assets to list downloadable URLs; download to save them locally.`, res.Description, res.Path),
	}

	cmd.AddCommand(app.createPlainCmd(res))
	if len(res.CreateModes) > 0 {
		for _, mode := range res.CreateModes {
			cmd.AddCommand(app.createModeCmd(res, mode))
		}
	}
	cmd.AddCommand(app.getCmd(res))
	if res.HasList {
		cmd.AddCommand(app.listCmd(res))
	}
	if res.HasDelete {
		cmd.AddCommand(app.deleteCmd(res))
	}
	cmd.AddCommand(app.waitCmd(res))
	cmd.AddCommand(app.streamCmd(res))
	cmd.AddCommand(app.assetsCmd(res))
	cmd.AddCommand(app.downloadCmd(res))
	// Static catalogs for resources that take model/action ids
	if res.Name == "text-to-image" || res.Name == "image-to-image" {
		cmd.AddCommand(app.imageModelsCmd(res))
	}
	if res.Name == "animation" {
		cmd.AddCommand(app.animationLibraryCmd())
	}
	return cmd
}

type createOpts struct {
	bodyFile string
	bodyJSON string
	sync     bool
	download bool
	outDir   string
	formats  []string
	textures bool
	slug     string
	pre      []string
	post     []string
}

func (app *App) createPlainCmd(res api.Resource) *cobra.Command {
	var opts createOpts
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a " + res.Name + " task",
		Long: `Create a task. Pass JSON via --body/--body-file and/or convenience flags.

--sync / --wait: do not exit until the task reaches a terminal status.
--download: after success, download assets (implies --sync; default glb / profile formats).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := parseBody(opts.bodyFile, opts.bodyJSON)
			if err != nil {
				return err
			}
			if body == nil {
				body = map[string]any{}
			}
			if err := mergeCreateFlags(cmd, body); err != nil {
				return err
			}
			return app.runCreate(res, body, opts)
		},
	}
	cmd.Flags().StringVar(&opts.bodyJSON, "body", "", "JSON request body")
	cmd.Flags().StringVar(&opts.bodyFile, "body-file", "", "Path to JSON request body file")
	addSyncDownloadFlags(cmd, &opts)
	addCreateFlags(cmd, res)
	return cmd
}

func (app *App) createModeCmd(res api.Resource, mode string) *cobra.Command {
	var opts createOpts
	cmd := &cobra.Command{
		Use:        "create-" + mode,
		Deprecated: "use text-to-3d create; preview/refine retire March 15, 2027",
		Short:      "Create a " + res.Name + " " + mode + " task",
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := parseBody(opts.bodyFile, opts.bodyJSON)
			if err != nil {
				return err
			}
			if body == nil {
				body = map[string]any{}
			}
			body["mode"] = mode
			if err := mergeCreateFlags(cmd, body); err != nil {
				return err
			}
			return app.runCreate(res, body, opts)
		},
	}
	cmd.Flags().StringVar(&opts.bodyJSON, "body", "", "JSON request body")
	cmd.Flags().StringVar(&opts.bodyFile, "body-file", "", "Path to JSON request body file")
	addSyncDownloadFlags(cmd, &opts)
	addCreateFlags(cmd, res)
	return cmd
}

func addSyncDownloadFlags(cmd *cobra.Command, opts *createOpts) {
	cmd.Flags().BoolVar(&opts.sync, "sync", false, "Block until the task finishes (same as --wait)")
	cmd.Flags().BoolVar(&opts.sync, "wait", false, "Alias for --sync")
	cmd.Flags().BoolVar(&opts.download, "download", false, "After success, download assets (implies --sync)")
	cmd.Flags().StringVarP(&opts.outDir, "output", "o", "", "Directory for --download (default: <task-id>)")
	cmd.Flags().StringSliceVar(&opts.formats, "format", nil, "Download format(s): glb,fbx or repeat --format (default: glb / profile)")
	cmd.Flags().BoolVar(&opts.textures, "textures", false, "Also download loose PBR texture maps")
	cmd.Flags().StringVar(&opts.slug, "name", "", "Filename prefix for downloads (default: model)")
	cmd.Flags().StringArrayVar(&opts.pre, "pre", nil, "Shell before create (repeatable); {{out}}/MESHY_* available after out dir exists")
	cmd.Flags().StringArrayVar(&opts.post, "post", nil, "Shell after success (repeatable); cwd=output when downloading")
}

func addCreateFlags(cmd *cobra.Command, res api.Resource) {
	if res.Legacy() {
		addCreativeCreateFlags(cmd, res)
		return
	}
	addV2CreateFlags(cmd, res)
	on := func(field string, add func()) {
		if acceptsField(res.Name, field) {
			add()
		}
	}
	on("prompt", func() { cmd.Flags().String("prompt", "", "Text prompt") })
	if acceptsField(res.Name, "image_url") || aliasOn(res.Name, "image-url") {
		cmd.Flags().String("image-url", "", "Image URL, data URI, or local file path")
		cmd.Flags().String("image-file", "", "Local image file (converted to data URI)")
	}
	on("image_urls", func() {
		cmd.Flags().StringSlice("image-urls", nil, "Multiple image URLs, data URIs, or local paths")
		cmd.Flags().StringSlice("image-files", nil, "Local image files (converted to data URIs)")
	})
	on("reference_image_urls", func() {
		cmd.Flags().StringSlice("reference-image-urls", nil, "Reference images (URL, data URI, or local path)")
	})
	on("model_url", func() { cmd.Flags().String("model-url", "", "Input model URL or local path (data URI)") })
	on("input_task_id", func() { cmd.Flags().String("input-task-id", "", "Upstream Meshy task id") })
	on("preview_task_id", func() { cmd.Flags().String("preview-task-id", "", "Preview task id (text-to-3d refine)") })
	if acceptsField(res.Name, "model_type") || aliasOn(res.Name, "model-type") {
		cmd.Flags().String("model-type", "", "Legacy pipeline alias: standard | smart-topology (prefer --ai-model)")
	}
	on("ai_model", func() {
		cmd.Flags().String("ai-model", "", "AI model (latest, meshy-7.5, meshy-t3-preview, meshy-6-lite, meshy-t2.5, nano-banana, …). meshy-5 is retired")
	})
	on("topology", func() { cmd.Flags().String("topology", "", "triangle | quad") })
	on("target_polycount", func() { cmd.Flags().Int("target-polycount", 0, "Target polycount") })
	on("decimation_mode", func() { cmd.Flags().Int("decimation-mode", 0, "Adaptive decimation 1–4 (ultra…low)") })
	on("should_remesh", func() { cmd.Flags().Bool("should-remesh", false, "Enable remesh phase") })
	on("save_pre_remeshed_model", func() { cmd.Flags().Bool("save-pre-remeshed-model", false, "Also store pre-remesh GLB") })
	on("pose_mode", func() { cmd.Flags().String("pose-mode", "", "a-pose | t-pose") })
	on("geometry_resolution", func() {
		cmd.Flags().String("geometry-resolution", "", "Geometry detail: standard | 2k | 4k (meshy-7.5 or meshy-7.1; endpoint/model limits apply)")
	})
	on("mode", func() {
		cmd.Flags().String("mode", "", "Request mode (text-to-3d, text-to-motion prime|swift, print split auto|by_parts|by_color)")
	})
	on("duration", func() { cmd.Flags().Float64("duration", 0, "Text-to-motion clip length in seconds (2–10, step 0.5)") })
	on("target_formats", func() {
		cmd.Flags().StringSlice("target-formats", nil, "Output formats, CSV or repeatable (glb,fbx,obj,stl,usdz,3mf,blend)")
	})
	on("should_texture", func() { cmd.Flags().Bool("should-texture", false, "Enable texturing") })
	on("enable_pbr", func() { cmd.Flags().Bool("enable-pbr", false, "Enable PBR maps") })
	on("texture_prompt", func() { cmd.Flags().String("texture-prompt", "", "Texture text prompt") })
	on("texture_image_url", func() {
		cmd.Flags().String("texture-image-url", "", "Texture reference image URL, data URI, or local file")
		cmd.Flags().String("texture-image-file", "", "Local texture guide image file")
	})
	on("texture_image_urls", func() {
		cmd.Flags().StringSlice("texture-image-urls", nil, "1–4 texture reference views (multi-image-to-3d, Meshy 7)")
		cmd.Flags().StringSlice("texture-image-files", nil, "Local files for --texture-image-urls")
	})
	on("texture_resolution", func() { cmd.Flags().String("texture-resolution", "", "Base color resolution: 2k | 4k | 8k") })
	on("image_enhancement", func() { cmd.Flags().Bool("image-enhancement", false, "Input image enhancement (meshy-6+)") })
	on("remove_lighting", func() { cmd.Flags().Bool("remove-lighting", false, "Remove baked lighting from textures") })
	if aliasOn(res.Name, "text-style-prompt") {
		cmd.Flags().String("text-style-prompt", "", "Legacy alias for Retexture --texture-prompt")
		cmd.Flags().String("image-style-url", "", "Retexture: style image URL, data URI, or local path")
		cmd.Flags().String("image-style-file", "", "Retexture: local style image file")
		cmd.Flags().Bool("enable-original-uv", false, "Legacy alias for --uv-mode preserve (false selects regenerate)")
	}
	on("multiview_image_urls", func() {
		cmd.Flags().StringSlice("multiview-image-urls", nil, "Retexture: 1–4 views of one object (requires texture_model meshy-7)")
		cmd.Flags().StringSlice("multiview-image-files", nil, "Local files for --multiview-image-urls")
	})
	on("aspect_ratio", func() { cmd.Flags().String("aspect-ratio", "", "Image aspect ratio (1:1, 16:9, …)") })
	on("generate_multi_view", func() { cmd.Flags().Bool("generate-multi-view", false, "Generate multi-view images") })
	if aliasOn(res.Name, "remove-background") {
		cmd.Flags().Bool("remove-background", false, "Legacy alias for --background transparent (true) or opaque (false)")
	}
	on("moderation", func() { cmd.Flags().Bool("moderation", false, "Content moderation on inputs") })
	on("auto_size", func() { cmd.Flags().Bool("auto-size", false, "AI real-world size estimation") })
	on("origin_at", func() { cmd.Flags().String("origin-at", "", "bottom | center (with auto-size / resize)") })
	on("alpha_thumbnail", func() { cmd.Flags().Bool("alpha-thumbnail", false, "Render an RGBA thumbnail") })
	on("multi_view_thumbnails", func() { cmd.Flags().Bool("multi-view-thumbnails", false, "Also render 4-view thumbnails") })
	on("resize_height", func() { cmd.Flags().Float64("resize-height", 0, "Resize height in meters") })
	on("resize_longest_side", func() { cmd.Flags().Float64("resize-longest-side", 0, "Resize longest side in meters") })
	on("height_meters", func() { cmd.Flags().Float64("height-meters", 0, "Character height for rigging") })
	on("animation_type", func() { cmd.Flags().String("animation-type", "", "Rigging skeleton: biped | quadruped") })
	on("action_id", func() { cmd.Flags().Int("action-id", 0, "Animation action_id (see animation library)") })
	on("action_ids", func() {
		cmd.Flags().IntSlice("action-ids", nil, "Apply several library actions as clips in one file (max 10)")
	})
	on("motion_task_id", func() {
		cmd.Flags().String("motion-task-id", "", "Text-to-motion or video-to-motion task to retarget (biped rigs only)")
	})
	on("rig_task_id", func() { cmd.Flags().String("rig-task-id", "", "Rigging task id (animation)") })
	on("post_process", func() {
		cmd.Flags().String("post-process-operation", "", "Animation post_process.operation_type: change_fps|fbx2usdz|extract_armature")
		cmd.Flags().Int("post-process-fps", 0, "Animation post_process.fps (24|25|30|60)")
	})
	on("max_colors", func() { cmd.Flags().Int("max-colors", 0, "Multi-color print: palette size 1–16") })
	on("style", func() { cmd.Flags().String("style", "", "Multi-color placement: realistic | cartoon") })
	on("max_depth", func() { cmd.Flags().Int("max-depth", 0, "Multi-color quadtree depth (realistic style)") })
	on("printer_brand", func() {
		cmd.Flags().String("printer-brand", "", "Multi-color 3MF slicer preset: bambu, anycubic, creality, flashforge, snapmaker, elegoo, prusa, qidi, ankermake")
	})
	on("printer_type", func() { cmd.Flags().String("printer-type", "", "Analyze/repair wall check: fdm | sla | full_color") })
	on("intended_print_height_mm", func() { cmd.Flags().Float64("intended-print-height-mm", 0, "Planned print height in millimeters") })
	on("intended_print_longest_side_mm", func() {
		cmd.Flags().Float64("intended-print-longest-side-mm", 0, "Planned print longest side in millimeters")
	})
	on("layout", func() { cmd.Flags().String("layout", "", "Print split arrangement: assembled | on_plate") })
	on("connectors", func() { cmd.Flags().Bool("connectors", false, "Print split: add mortise-and-tenon connectors") })
	on("connector_type", func() { cmd.Flags().String("connector-type", "", "Print split connector shape: cube | cylinder") })
	on("connector_size", func() { cmd.Flags().Float64("connector-size", 0, "Print split connector size relative to the cut") })
	on("connector_height", func() { cmd.Flags().Float64("connector-height", 0, "Print split connector height relative to the cut") })
}

func addCreativeCreateFlags(cmd *cobra.Command, res api.Resource) {
	cmd.Flags().String("task-name", "", "Creative Lab task name (distinct from download --name)")
	image := strings.HasSuffix(res.Name, "-prototype") || res.Name == "cl-fidget-collapsible"
	if image {
		cmd.Flags().String("image-url", "", "Image URL, data URI, or local file path")
		cmd.Flags().String("image-file", "", "Local image file (converted to data URI)")
	}
	if strings.HasSuffix(res.Name, "-build") {
		cmd.Flags().String("input-task-id", "", "Succeeded prototype task id")
	}
	if res.Name == "cl-keycap-build" {
		cmd.Flags().String("candidate-id", "", "candidate_ids entry from the keycap prototype")
	}
	switch res.Name {
	case "cl-keychain-prototype", "cl-fridge-magnet-prototype", "cl-figure-prototype",
		"cl-vinyl-figure-prototype", "cl-brick-figure-prototype", "cl-lamp-prototype", "cl-keycap-prototype":
		cmd.Flags().Bool("remove-background", false, "Remove the background from the prototype image")
	}
	if res.Name == "cl-keychain-prototype" {
		cmd.Flags().String("name-text", "", "Name printed on the keychain face, up to 10 characters")
	}
	if res.Name == "cl-fidget-pixel-prototype" {
		cmd.Flags().String("pixel-type", "", "What the photo shows: person | other")
	}
	if res.Name == "cl-keychain-build" || res.Name == "cl-fridge-magnet-build" {
		cmd.Flags().String("badge-shape", "", "Outline when the subject is not traced: circle | rounded-rect | hexagon | shield | star")
		cmd.Flags().Float64("size-mm", 0, "Bounding square edge in millimeters")
		cmd.Flags().Float64("relief-height-mm", 0, "Maximum relief height above the base, in millimeters")
		cmd.Flags().String("output-format", "", "Result file: glb | obj | zip")
	}
	if res.Name == "cl-lamp-build" {
		cmd.Flags().Float64("diameter-mm", 0, "Largest lampshade dimension in millimeters (50–400)")
		cmd.Flags().Float64("thickness-mm", 0, "Lampshade wall thickness in millimeters")
		cmd.Flags().Float64("cut-amount-percent", 0, "Percent of height to flatten at the bottom")
		cmd.Flags().String("light-source-preset", "", "Light fixture preset, such as bambu_mh001_60mm")
		cmd.Flags().String("output-format", "", "Result file: stl")
	}
	if res.Name == "cl-fidget-pixel-build" {
		cmd.Flags().String("shape", "", "Fidget-pixel piece shape: square | hex")
		cmd.Flags().Int("grid-size", 0, "Fidget-pixel grid cells per side: 16 | 32")
		cmd.Flags().Int("piece-size-mm", 0, "Fidget-pixel piece edge in mm: 6 | 8 | 10")
		cmd.Flags().Int("color-count", 0, "Fidget-pixel palette size 1–8")
		cmd.Flags().Int("piece-height-mm", 0, "Fidget-pixel piece height in mm (10–80)")
		cmd.Flags().String("output-format", "", "Fidget-pixel result format (3mf)")
	}
}

func mergeCreateFlags(cmd *cobra.Command, body map[string]any) error {
	if err := mergeV2CreateFlags(cmd, body); err != nil {
		return err
	}
	setStr := func(flag, key string) {
		if cmd.Flags().Changed(flag) {
			v, _ := cmd.Flags().GetString(flag)
			if v != "" {
				body[key] = v
			}
		}
	}
	setBool := func(flag, key string) {
		if cmd.Flags().Changed(flag) {
			v, _ := cmd.Flags().GetBool(flag)
			body[key] = v
		}
	}
	setInt := func(flag, key string) {
		if cmd.Flags().Changed(flag) {
			v, _ := cmd.Flags().GetInt(flag)
			body[key] = v
		}
	}
	setFloat := func(flag, key string) {
		if cmd.Flags().Changed(flag) {
			v, _ := cmd.Flags().GetFloat64(flag)
			body[key] = v
		}
	}
	setStr("prompt", "prompt")
	setStr("negative-prompt", "negative_prompt")
	setStr("task-name", "name")
	setStr("name-text", "name_text")
	setStr("candidate-id", "candidate_id")
	setStr("input-task-id", "input_task_id")
	setStr("preview-task-id", "preview_task_id")
	setStr("ai-model", "ai_model")
	setStr("model-type", "model_type")
	setStr("geometry-resolution", "geometry_resolution")
	setStr("mode", "mode")
	setStr("animation-type", "animation_type")
	setStr("motion-task-id", "motion_task_id")
	setStr("style", "style")
	setStr("printer-brand", "printer_brand")
	setStr("printer-type", "printer_type")
	setStr("layout", "layout")
	setStr("connector-type", "connector_type")
	setStr("texture-prompt", "texture_prompt")
	setStr("text-style-prompt", "text_style_prompt")
	setStr("texture-resolution", "texture_resolution")
	setStr("topology", "topology")
	setStr("pose-mode", "pose_mode")
	setStr("aspect-ratio", "aspect_ratio")
	setStr("origin-at", "origin_at")
	setStr("rig-task-id", "rig_task_id")
	setBool("should-texture", "should_texture")
	setBool("enable-pbr", "enable_pbr")
	setBool("should-remesh", "should_remesh")
	setBool("save-pre-remeshed-model", "save_pre_remeshed_model")
	setBool("generate-multi-view", "generate_multi_view")
	setBool("image-enhancement", "image_enhancement")
	setBool("remove-lighting", "remove_lighting")
	setBool("moderation", "moderation")
	setBool("auto-size", "auto_size")
	setBool("alpha-thumbnail", "alpha_thumbnail")
	setBool("multi-view-thumbnails", "multi_view_thumbnails")
	setBool("enable-original-uv", "enable_original_uv")
	setBool("remove-background", "remove_background")
	setBool("convert-format-only", "convert_format_only")
	setBool("connectors", "connectors")
	setInt("target-polycount", "target_polycount")
	setInt("decimation-mode", "decimation_mode")
	setInt("action-id", "action_id")
	setInt("max-colors", "max_colors")
	setInt("max-depth", "max_depth")
	setInt("seed", "seed")
	setInt("count", "count")
	setFloat("resize-height", "resize_height")
	setFloat("resize-longest-side", "resize_longest_side")
	setFloat("height-meters", "height_meters")
	setFloat("duration", "duration")
	setFloat("intended-print-height-mm", "intended_print_height_mm")
	setFloat("intended-print-longest-side-mm", "intended_print_longest_side_mm")
	setFloat("connector-size", "connector_size")
	setFloat("connector-height", "connector_height")

	if cmd.Flags().Changed("action-ids") {
		ids, _ := cmd.Flags().GetIntSlice("action-ids")
		if len(ids) > 0 {
			body["action_ids"] = ids
		}
	}
	setOptInt := func(flag, key string) {
		if cmd.Flags().Changed(flag) {
			v, _ := cmd.Flags().GetInt(flag)
			nestField(body, "options", key, v)
		}
	}
	setOptFloat := func(flag, key string) {
		if cmd.Flags().Changed(flag) {
			v, _ := cmd.Flags().GetFloat64(flag)
			nestField(body, "options", key, v)
		}
	}
	setOptStr := func(flag, key string) {
		if cmd.Flags().Changed(flag) {
			v, _ := cmd.Flags().GetString(flag)
			if v != "" {
				nestField(body, "options", key, v)
			}
		}
	}
	setOptInt("grid-size", "grid_size")
	setOptInt("piece-size-mm", "piece_size_mm")
	setOptInt("color-count", "color_count")
	setOptInt("piece-height-mm", "piece_height_mm")
	setOptFloat("size-mm", "size_mm")
	setOptFloat("relief-height-mm", "relief_height_mm")
	setOptFloat("diameter-mm", "diameter_mm")
	setOptFloat("thickness-mm", "thickness_mm")
	setOptFloat("cut-amount-percent", "cut_amount_percent")
	setOptStr("badge-shape", "badge_shape")
	setOptStr("light-source-preset", "light_source_preset")
	if cmd.Flags().Changed("shape") {
		if v, _ := cmd.Flags().GetString("shape"); v != "" {
			nestField(body, "options", "shape", v)
		}
	}
	if cmd.Flags().Changed("output-format") {
		if v, _ := cmd.Flags().GetString("output-format"); v != "" {
			nestField(body, "output", "format", v)
		}
	}
	if cmd.Flags().Changed("pixel-type") {
		if v, _ := cmd.Flags().GetString("pixel-type"); v != "" {
			body["type"] = v
		}
	}

	// Animation nested post_process
	if cmd.Flags().Changed("post-process-operation") {
		op, _ := cmd.Flags().GetString("post-process-operation")
		if op != "" {
			pp := map[string]any{"operation_type": op}
			if cmd.Flags().Changed("post-process-fps") {
				fps, _ := cmd.Flags().GetInt("post-process-fps")
				pp["fps"] = fps
			}
			body["post_process"] = pp
		}
	}

	// target_formats
	if cmd.Flags().Changed("target-formats") {
		v, _ := cmd.Flags().GetStringSlice("target-formats")
		var formats []string
		for _, item := range v {
			for _, p := range strings.Split(item, ",") {
				p = strings.TrimSpace(p)
				if p != "" {
					formats = append(formats, p)
				}
			}
		}
		if len(formats) > 0 {
			body["target_formats"] = formats
		}
	}

	// Image inputs: URL / data URI / local file → data URI
	if cmd.Flags().Changed("image-file") {
		path, _ := cmd.Flags().GetString("image-file")
		uri, err := ImageFileToDataURI(path)
		if err != nil {
			return err
		}
		body["image_url"] = uri
	} else if cmd.Flags().Changed("image-url") {
		v, _ := cmd.Flags().GetString("image-url")
		uri, err := ResolveImageInput(v)
		if err != nil {
			return err
		}
		body["image_url"] = uri
	}
	if cmd.Flags().Changed("texture-image-file") {
		path, _ := cmd.Flags().GetString("texture-image-file")
		uri, err := ImageFileToDataURI(path)
		if err != nil {
			return err
		}
		body["texture_image_url"] = uri
	} else if cmd.Flags().Changed("texture-image-url") {
		v, _ := cmd.Flags().GetString("texture-image-url")
		uri, err := ResolveImageInput(v)
		if err != nil {
			return err
		}
		body["texture_image_url"] = uri
	}
	// retexture style image
	if cmd.Flags().Changed("image-style-file") {
		path, _ := cmd.Flags().GetString("image-style-file")
		uri, err := ImageFileToDataURI(path)
		if err != nil {
			return err
		}
		body["image_style_url"] = uri
	} else if cmd.Flags().Changed("image-style-url") {
		v, _ := cmd.Flags().GetString("image-style-url")
		uri, err := ResolveImageInput(v)
		if err != nil {
			return err
		}
		body["image_style_url"] = uri
	}
	if cmd.Flags().Changed("model-url") {
		value, _ := cmd.Flags().GetString("model-url")
		uri, err := ResolveModelInput(value)
		if err != nil {
			return err
		}
		body["model_url"] = uri
	}

	imageList, err := changedImageSlice(cmd, "image-urls", "image-files")
	if err != nil {
		return err
	}
	if len(imageList) > 0 {
		body["image_urls"] = imageList
	}
	textureViews, err := changedImageSlice(cmd, "texture-image-urls", "texture-image-files")
	if err != nil {
		return err
	}
	if len(textureViews) > 0 {
		body["texture_image_urls"] = textureViews
	}
	multiview, err := changedImageSlice(cmd, "multiview-image-urls", "multiview-image-files")
	if err != nil {
		return err
	}
	if len(multiview) > 0 {
		body["multiview_image_urls"] = multiview
	}

	// image-to-image only: reference_image_urls (do not set from image_urls for multi-image-to-3d)
	if cmd.Flags().Changed("reference-image-urls") {
		resolved, err := changedImageSlice(cmd, "reference-image-urls")
		if err != nil {
			return err
		}
		body["reference_image_urls"] = resolved
	}

	return nil
}

func nestField(body map[string]any, parent, key string, val any) {
	m, _ := body[parent].(map[string]any)
	if m == nil {
		m = map[string]any{}
		body[parent] = m
	}
	m[key] = val
}

func changedImageSlice(cmd *cobra.Command, flags ...string) ([]string, error) {
	var items []string
	for _, flag := range flags {
		if !cmd.Flags().Changed(flag) {
			continue
		}
		v, err := cmd.Flags().GetStringSlice(flag)
		if err != nil {
			return nil, err
		}
		items = append(items, v...)
	}
	if len(items) == 0 {
		return nil, nil
	}
	resolved := make([]string, 0, len(items))
	for _, item := range items {
		uri, err := ResolveImageInput(item)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, uri)
	}
	return resolved, nil
}

func parseBody(file, raw string) (map[string]any, error) {
	var data []byte
	switch {
	case file != "" && raw != "":
		return nil, fmt.Errorf("use only one of --body or --body-file")
	case file != "":
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		data = b
	case raw != "":
		data = []byte(raw)
	default:
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse JSON body: %w", err)
	}
	return m, nil
}

func (app *App) runCreate(res api.Resource, body map[string]any, opts createOpts) error {
	if err := prepareRequest(res, body, app.Profile, opts.formats); err != nil {
		return err
	}
	if err := RequireAPIKey(app.Client.APIKey); err != nil {
		return err
	}
	sync := opts.sync || opts.download || len(opts.post) > 0

	slug := opts.slug
	if slug == "" {
		slug = "model"
	}
	outDir := opts.outDir
	if outDir == "" && (opts.download || len(opts.pre) > 0 || len(opts.post) > 0) {
		outDir = slug
	}
	if outDir != "" {
		abs, err := filepath.Abs(outDir)
		if err != nil {
			return err
		}
		outDir = abs
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
	}

	hook := HookContext{
		Workflow: res.Name,
		Name:     slug,
		OutDir:   outDir,
		Session:  app.Session,
	}
	if app.Profile != nil {
		hook.Profile = app.Profile.Name
	}
	logHook := func(format string, args ...any) {
		if !app.JSON && !app.Quiet {
			fmt.Fprintf(os.Stderr, format+"\n", args...)
		}
	}
	if len(opts.pre) > 0 {
		if err := RunHooks(opts.pre, hook, outDir, logHook); err != nil {
			return fmt.Errorf("pre hook: %w", err)
		}
	}

	id, err := app.Client.Create(app.ctx(), res.Path, body)
	if err != nil {
		return err
	}
	if err := app.trackTask(res.Name, id, res.TaskPath(id), "PENDING"); err != nil {
		return fmt.Errorf("track task: %w", err)
	}
	if !sync {
		return app.Print.PrintCreate(id, map[string]any{"resource": res.Name})
	}
	t, err := app.waitForTask(res, id)
	if err != nil {
		return err
	}

	var saved map[string]string
	if opts.download || len(opts.post) > 0 {
		if t.Status() != "SUCCEEDED" {
			_ = app.Print.PrintAny(t)
			return fmt.Errorf("task %s finished with status %s; nothing to download", id, t.Status())
		}
		if opts.download || len(opts.post) > 0 {
			// Always materialize assets when post hooks need paths
			wantDL := opts.download || len(opts.post) > 0
			if wantDL {
				saved, err = app.downloadTaskAssets(res, id, t, downloadOpts{
					outDir:   outDir,
					formats:  opts.formats,
					textures: opts.textures,
					slug:     slug,
				})
				if err != nil {
					return err
				}
				saved = absFileMap(saved)
			}
		}
	}

	hook.TaskID = id
	hook.Status = t.Status()
	hook.Files = saved
	if outDir != "" {
		hook.OutDir = outDir
	}
	if len(opts.post) > 0 {
		if err := RunHooks(opts.post, hook, outDir, logHook); err != nil {
			return fmt.Errorf("post hook: %w", err)
		}
	}

	if opts.download {
		if app.JSON {
			return app.Print.JSONValue(map[string]any{
				"task":  t,
				"files": saved,
			})
		}
		_ = app.Print.PrintAny(t)
		for k, p := range saved {
			fmt.Fprintf(app.Print.Out, "saved %s → %s\n", k, p)
		}
		return nil
	}
	return app.Print.PrintAny(t)
}

func (app *App) waitForTask(res api.Resource, id string) (api.Task, error) {
	return app.waitForTaskMode(res, id, app.PreferStream)
}

func (app *App) waitForTaskMode(res api.Resource, id string, useStream bool) (api.Task, error) {
	showProgress := !app.JSON && !app.Quiet
	opts := api.WaitOptions{
		Interval: app.PollEvery,
		Timeout:  app.WaitTimeout,
		OnUpdate: func(task api.Task) {
			if showProgress {
				fmt.Fprintf(os.Stderr, "\rstatus=%s progress=%v   ", task.Status(), task.Progress())
			}
			if app.Store != nil {
				_ = app.Store.UpdateTaskStatus(id, task.Status())
			}
		},
	}
	var (
		t   api.Task
		err error
	)
	if useStream {
		t, err = app.Client.WaitStream(app.ctx(), res.StreamPath(id), opts)
	} else {
		t, err = app.Client.Wait(app.ctx(), res.TaskPath(id), opts)
	}
	if showProgress {
		fmt.Fprintln(os.Stderr)
	}
	if err != nil {
		return t, err
	}
	if app.Store != nil {
		_ = app.Store.UpdateTaskStatus(id, t.Status())
	}
	_ = app.trackTask(res.Name, id, res.TaskPath(id), t.Status())
	return t, nil
}

func (app *App) getCmd(res api.Resource) *cobra.Command {
	return &cobra.Command{
		Use:   "get <task-id>",
		Short: "Get a " + res.Name + " task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := RequireAPIKey(app.Client.APIKey); err != nil {
				return err
			}
			id := args[0]
			t, err := app.Client.Get(app.ctx(), res.TaskPath(id))
			if err != nil {
				return err
			}
			_ = app.trackTask(res.Name, id, res.TaskPath(id), t.Status())
			return app.Print.PrintAny(t)
		},
	}
}

func (app *App) listCmd(res api.Resource) *cobra.Command {
	var pageNum, pageSize int
	var sortBy string
	var all bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List " + res.Name + " tasks",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := RequireAPIKey(app.Client.APIKey); err != nil {
				return err
			}
			var tasks api.TaskPage
			var err error
			if all {
				tasks, err = app.Client.ListResourceAll(app.ctx(), res, pageNum, pageSize, sortBy)
			} else {
				tasks, err = app.Client.ListResource(app.ctx(), res, pageNum, pageSize, sortBy)
			}
			if err != nil {
				return err
			}
			if res.Legacy() {
				return app.Print.PrintAny(tasks.Data)
			}
			return app.Print.PrintAny(tasks)
		},
	}
	cmd.Flags().IntVar(&pageNum, "page", 1, "Page number")
	cmd.Flags().IntVar(&pageSize, "page-size", 10, "Page size")
	cmd.Flags().StringVar(&sortBy, "sort", "", "Sort key; a leading - sorts descending (default -created_at)")
	cmd.Flags().BoolVar(&all, "all", false, "Follow has_more and return every page from --page onward")
	return cmd
}

func (app *App) deleteCmd(res api.Resource) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <task-id>",
		Short: "Delete a " + res.Name + " task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := RequireAPIKey(app.Client.APIKey); err != nil {
				return err
			}
			id := args[0]
			if err := app.Client.Delete(app.ctx(), res.TaskPath(id)); err != nil {
				return err
			}
			if app.JSON {
				return app.Print.JSONValue(map[string]any{"deleted": id, "resource": res.Name})
			}
			fmt.Fprintf(app.Print.Out, "deleted %s\n", id)
			return nil
		},
	}
}

func (app *App) waitCmd(res api.Resource) *cobra.Command {
	var useStream bool
	cmd := &cobra.Command{
		Use:     "wait <task-id>",
		Aliases: []string{"sync"},
		Short:   "Wait until " + res.Name + " task is terminal (poll or SSE)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := RequireAPIKey(app.Client.APIKey); err != nil {
				return err
			}
			t, err := app.waitForTaskMode(res, args[0], useStream || app.PreferStream)
			if err != nil {
				return err
			}
			return app.Print.PrintAny(t)
		},
	}
	cmd.Flags().BoolVar(&useStream, "stream", false, "Use SSE stream instead of polling")
	return cmd
}

func (app *App) streamCmd(res api.Resource) *cobra.Command {
	return &cobra.Command{
		Use:   "stream <task-id>",
		Short: "SSE-wait until " + res.Name + " task is terminal",
		Long:  `Connect to GET …/:id/stream for real-time status updates (falls back to poll if stream unavailable).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := RequireAPIKey(app.Client.APIKey); err != nil {
				return err
			}
			t, err := app.waitForTaskMode(res, args[0], true)
			if err != nil {
				return err
			}
			return app.Print.PrintAny(t)
		},
	}
}

func (app *App) assetsCmd(res api.Resource) *cobra.Command {
	var (
		kind string
		wait bool
	)
	cmd := &cobra.Command{
		Use:   "assets <task-id>",
		Short: "List downloadable assets on a " + res.Name + " task",
		Long: `List asset names, kinds, and URLs available on the task payload.

Works for model_urls (3D), image_urls (text/image-to-image), nested result.*
URLs (rigging/animation), thumbnails, and textures.

Use the name column with:  meshy ` + res.Name + ` download <id> --name <name>`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := RequireAPIKey(app.Client.APIKey); err != nil {
				return err
			}
			id := args[0]
			var t api.Task
			var err error
			if wait {
				t, err = app.waitForTask(res, id)
			} else {
				t, err = app.Client.Get(app.ctx(), res.TaskPath(id))
			}
			if err != nil {
				return err
			}
			assets := api.FilterAssets(t.Assets(), "", kind)
			if app.JSON {
				return app.Print.JSONValue(map[string]any{
					"task_id": id,
					"status":  t.Status(),
					"assets":  assets,
				})
			}
			if len(assets) == 0 {
				fmt.Fprintf(app.Print.Out, "no assets on task %s (status=%s)\n", id, t.Status())
				return nil
			}
			fmt.Fprintf(app.Print.Out, "task %s  status=%s  %d asset(s)\n", id, t.Status(), len(assets))
			for _, a := range assets {
				fmt.Fprintf(app.Print.Out, "  %-28s  %-10s  %s\n", a.Name, a.Kind, a.URL)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "Filter by kind: model, image, texture, animation, other")
	cmd.Flags().BoolVar(&wait, "sync", false, "Wait for terminal status before listing")
	cmd.Flags().BoolVar(&wait, "wait", false, "Alias for --sync")
	return cmd
}

func (app *App) downloadCmd(res api.Resource) *cobra.Command {
	var opts downloadOpts
	var kind string
	cmd := &cobra.Command{
		Use:   "download <task-id>",
		Short: "Download assets from a " + res.Name + " task",
		Long: `Download task assets to disk.

Discovers model_urls, image_urls, texture_urls (PBR maps), nested result fields, etc.

  meshy ` + res.Name + ` assets <task-id>
  meshy ` + res.Name + ` download <task-id>                  # default: glb (or images)
  meshy ` + res.Name + ` download <task-id> --format glb,fbx
  meshy ` + res.Name + ` download <task-id> --format glb --textures
  meshy ` + res.Name + ` download <task-id> --all -o ./out

Default: glb if present; else generated images; profile may add formats.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := RequireAPIKey(app.Client.APIKey); err != nil {
				return err
			}
			id := args[0]
			var t api.Task
			var err error
			if opts.wait {
				t, err = app.waitForTask(res, id)
			} else {
				t, err = app.Client.Get(app.ctx(), res.TaskPath(id))
			}
			if err != nil {
				return err
			}
			if kind != "" {
				opts.kinds = []string{kind}
			}
			saved, err := app.downloadTaskAssets(res, id, t, opts)
			if err != nil {
				return err
			}
			if app.JSON {
				return app.Print.JSONValue(map[string]any{"task_id": id, "status": t.Status(), "files": saved})
			}
			for k, p := range saved {
				fmt.Fprintf(app.Print.Out, "saved %s → %s\n", k, p)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&opts.outDir, "output", "o", "", "Output directory (default: task id)")
	cmd.Flags().StringVar(&opts.slug, "name", "", "Filename prefix (default: model)")
	cmd.Flags().StringSliceVar(&opts.formats, "format", nil, "Format(s) to download: glb,fbx,base_color (repeatable or CSV)")
	cmd.Flags().StringVar(&kind, "kind", "", "Download all assets of kind (model, image, texture, ...)")
	cmd.Flags().BoolVar(&opts.all, "all", false, "Download every available asset")
	cmd.Flags().BoolVar(&opts.textures, "textures", false, "Also download loose PBR texture maps")
	cmd.Flags().BoolVar(&opts.wait, "sync", false, "Wait for terminal status before downloading")
	cmd.Flags().BoolVar(&opts.wait, "wait", false, "Alias for --sync")
	return cmd
}

func (app *App) imageModelsCmd(res api.Resource) *cobra.Command {
	return &cobra.Command{
		Use:   "models",
		Short: "List known ai_model values for " + res.Name,
		Long:  `Static catalog of documented Meshy image ai_model IDs (from API docs). Pass with --ai-model or --body.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			type row struct {
				ID          string `json:"id"`
				Description string `json:"description"`
			}
			var rows []row
			for _, m := range api.KnownImageModels {
				rows = append(rows, row{ID: m.ID, Description: m.Description})
			}
			if app.JSON {
				return app.Print.JSONValue(rows)
			}
			fmt.Fprintln(app.Print.Out, "Known ai_model values (from docs):")
			for _, m := range rows {
				fmt.Fprintf(app.Print.Out, "  %-18s  %s\n", m.ID, m.Description)
			}
			fmt.Fprintf(app.Print.Out, "\nExample:\n  meshy %s create --ai-model nano-banana --prompt \"...\" --sync\n", res.Name)
			return nil
		},
	}
}

func (app *App) animationLibraryCmd() *cobra.Command {
	var search, category, subCategory, actionIDs string
	cmd := &cobra.Command{
		Use:   "library",
		Short: "List preset animations (action_id catalog)",
		Long:  `GET /openapi/v2/animations/library. Use action_id values with animation create --action-id or --action-ids.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := RequireAPIKey(app.Client.APIKey); err != nil {
				return err
			}
			raw, err := app.Client.AnimationLibrary(app.ctx(), api.AnimationLibraryQuery{
				Search:      search,
				Category:    category,
				SubCategory: subCategory,
				ActionIDs:   actionIDs,
			})
			if err != nil {
				return fmt.Errorf("fetch animation library: %w", err)
			}
			if app.JSON {
				var v any
				if err := json.Unmarshal(raw, &v); err != nil {
					return err
				}
				return app.Print.JSONValue(v)
			}
			fmt.Fprintln(app.Print.Out, string(raw))
			return nil
		},
	}
	cmd.Flags().StringVar(&search, "search", "", "Case-insensitive match on name or key")
	cmd.Flags().StringVar(&category, "category", "", "WalkAndRun | BodyMovements | DailyActions | Fighting | Dancing")
	cmd.Flags().StringVar(&subCategory, "sub-category", "", "Exact sub_category match")
	cmd.Flags().StringVar(&actionIDs, "action-ids", "", "Comma-separated action_id values to return (max 200)")
	return cmd
}
