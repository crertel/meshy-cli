package cli

import "strings"

// Documented request fields from the pinned Meshy API v2 spec
// (internal/api/testdata/openapi-v2.json). Used to scope defaults and create flags.
// Explicit JSON via --body can still send fields the pin has not listed yet.
var requestFields = map[string]string{
	"text-to-3d":        "add_low_poly ai_model alpha_thumbnail auto_size decimation_mode enable_pbr geometry_resolution low_poly_detail low_poly_target_formats mode model_type moderation origin_at pose_mode preview_task_id prompt remove_lighting should_remesh should_texture target_formats target_polycount texture_image_url texture_model texture_prompt texture_resolution thumbnail_resolution topology",
	"image-to-3d":       "add_low_poly ai_model auto_polycount auto_size decimation_mode enable_pbr geometry_resolution image_enhancement image_url input_task_id low_poly_detail low_poly_target_formats moderation multi_view_thumbnails origin_at pose_mode remove_lighting save_pre_remeshed_model should_remesh should_texture target_formats target_polycount texture_image_url texture_model texture_prompt texture_resolution thumbnail_resolution topology",
	"multi-image-to-3d": "add_low_poly ai_model auto_size decimation_mode enable_pbr geometry_resolution image_enhancement image_urls input_task_id low_poly_detail low_poly_target_formats moderation multi_view_thumbnails origin_at pose_mode remove_lighting save_pre_remeshed_model should_remesh should_texture target_formats target_polycount texture_image_url texture_image_urls texture_model texture_prompt texture_resolution thumbnail_resolution topology",
	"remesh":            "decimation_mode input_task_id model_url target_formats target_polycount thumbnail_resolution topology",
	"convert":           "input_task_id model_url target_formats",
	"resize":            "auto_size input_task_id model_url origin_at resize_height resize_longest_side",
	"uv-unwrap":         "input_task_id model_url",
	"model-edit":        "input_task_id model_url prompt reference_image_urls selection_face_indices",
	"retexture":         "enable_pbr input_task_id model_url multiview_image_urls remove_lighting target_formats texture_image_url texture_model texture_prompt texture_resolution thumbnail_resolution uv_mode",
	"rigging":           "animation_type height_meters include_fingers input_task_id model_url skeleton_template",
	"rigging-check":     "input_task_id",
	"animation":         "action_id action_ids motion_task_id post_process rig_task_id",
	"text-to-motion":    "duration mode prompt",
	"video-to-motion":   "video_url",
	"text-to-image":     "ai_model aspect_ratio background generate_multi_view pose_mode prompt",
	"image-to-image":    "ai_model aspect_ratio background generate_multi_view input_task_id prompt reference_image_urls",
	"print-multi-color": "input_task_id max_colors max_depth model_url printer_brand style",
	"print-analyze":     "input_task_id intended_print_height_mm intended_print_longest_side_mm model_url printer_type",
	"print-repair":      "input_task_id intended_print_height_mm intended_print_longest_side_mm model_url printer_type thumbnail_resolution",
	"print-split":       "connector_height connector_size connector_type connectors input_task_id keep_texture layout mode prompt target_formats",
	"relief":            "base_thickness_mm bend_angle bend_axis bend_mode carving_depth_mm carving_mode color_mapping image_url mesh_resolution removal_threshold remove_base should_generate_model size_mm target_formats variant",
}

func acceptsField(resource, field string) bool {
	for _, candidate := range strings.Fields(requestFields[resource]) {
		if candidate == field {
			return true
		}
	}
	return false
}

// aliasOn reports legacy flags that prepareRequest translates before the request is sent.
func aliasOn(resource, flag string) bool {
	switch resource {
	case "image-to-3d":
		return flag == "model-type"
	case "retexture":
		switch flag {
		case "text-style-prompt", "image-style-url", "image-style-file", "enable-original-uv":
			return true
		}
	case "text-to-image":
		return flag == "remove-background"
	case "image-to-image":
		switch flag {
		case "remove-background", "image-url", "image-file":
			return true
		}
	}
	return false
}
