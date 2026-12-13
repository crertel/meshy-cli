package cli

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/crertel/meshy-cli/internal/api"
	"github.com/spf13/cobra"
)

func addV2CreateFlags(cmd *cobra.Command, res api.Resource) {
	on := func(field string, add func()) {
		if acceptsField(res.Name, field) {
			add()
		}
	}
	on("texture_model", func() {
		cmd.Flags().String("texture-model", "", "Texture model: meshy-7 (CLI default), meshy-n1, meshy-6-lite")
	})
	on("uv_mode", func() { cmd.Flags().String("uv-mode", "", "Retexture UV layout: auto | preserve | regenerate") })
	on("background", func() { cmd.Flags().String("background", "", "Image background: transparent (API default) | opaque") })
	on("skeleton_template", func() { cmd.Flags().String("skeleton-template", "", "Rigging skeleton template (v2 default: mixamo)") })
	on("low_poly_detail", func() { cmd.Flags().String("low-poly-detail", "", "Additional low-poly detail: low | high") })
	on("variant", func() { cmd.Flags().String("variant", "", "Relief variant: low | high") })
	on("carving_mode", func() { cmd.Flags().String("carving-mode", "", "Relief carving: emboss | engrave") })
	on("bend_mode", func() { cmd.Flags().String("bend-mode", "", "Relief bend: off | convex | concave") })
	on("bend_axis", func() { cmd.Flags().String("bend-axis", "", "Relief bend axis: xz | yz") })
	on("video_url", func() {
		cmd.Flags().String("video-url", "", "Video URL, data URI, or local MP4/MOV/AVI path")
		cmd.Flags().String("video-file", "", "Local MP4/MOV/AVI video (converted to a data URI)")
	})
	on("auto_polycount", func() {
		cmd.Flags().Bool("auto-polycount", false, "Choose the face count automatically (omit target-polycount)")
	})
	on("add_low_poly", func() { cmd.Flags().Bool("add-low-poly", false, "Also generate a low-poly model (Meshy 7.5)") })
	on("include_fingers", func() { cmd.Flags().Bool("include-fingers", false, "Include finger bones in a biped rig") })
	on("keep_texture", func() { cmd.Flags().Bool("keep-texture", false, "Keep textures on split parts") })
	on("should_generate_model", func() {
		cmd.Flags().Bool("should-generate-model", false, "Generate the mesh (false returns only the depth map)")
	})
	on("remove_base", func() { cmd.Flags().Bool("remove-base", false, "Remove the base and background") })
	on("color_mapping", func() { cmd.Flags().Bool("color-mapping", false, "Color the model from the photo") })
	on("thumbnail_resolution", func() { cmd.Flags().Int("thumbnail-resolution", 0, "Preview dimensions: 512 | 1024") })
	on("mesh_resolution", func() { cmd.Flags().Int("mesh-resolution", 0, "Relief mesh resolution: 512–2048") })
	on("size_mm", func() { cmd.Flags().Float64("size-mm", 0, "Relief size in millimeters") })
	on("carving_depth_mm", func() { cmd.Flags().Float64("carving-depth-mm", 0, "Relief carving depth in millimeters") })
	on("base_thickness_mm", func() { cmd.Flags().Float64("base-thickness-mm", 0, "Relief base thickness in millimeters") })
	on("removal_threshold", func() { cmd.Flags().Float64("removal-threshold", 0, "Relief background removal threshold (0.01–1)") })
	on("bend_angle", func() { cmd.Flags().Float64("bend-angle", 0, "Relief bend angle in degrees") })
	on("low_poly_target_formats", func() { cmd.Flags().StringSlice("low-poly-target-formats", nil, "Additional low-poly output formats") })
	on("selection_face_indices", func() { cmd.Flags().IntSlice("selection-face-indices", nil, "Face indices to reshape") })
}

func mergeV2CreateFlags(cmd *cobra.Command, body map[string]any) error {
	if cmd.Flags().Changed("texture-model") {
		value, _ := cmd.Flags().GetString("texture-model")
		body["texture_model"] = value
	}
	if cmd.Flags().Changed("uv-mode") {
		value, _ := cmd.Flags().GetString("uv-mode")
		body["uv_mode"] = value
	}
	if cmd.Flags().Changed("background") {
		value, _ := cmd.Flags().GetString("background")
		body["background"] = value
	}
	if cmd.Flags().Changed("skeleton-template") {
		value, _ := cmd.Flags().GetString("skeleton-template")
		body["skeleton_template"] = value
	}
	if cmd.Flags().Changed("low-poly-detail") {
		value, _ := cmd.Flags().GetString("low-poly-detail")
		body["low_poly_detail"] = value
	}
	if cmd.Flags().Changed("variant") {
		value, _ := cmd.Flags().GetString("variant")
		body["variant"] = value
	}
	if cmd.Flags().Changed("carving-mode") {
		value, _ := cmd.Flags().GetString("carving-mode")
		body["carving_mode"] = value
	}
	if cmd.Flags().Changed("bend-mode") {
		value, _ := cmd.Flags().GetString("bend-mode")
		body["bend_mode"] = value
	}
	if cmd.Flags().Changed("bend-axis") {
		value, _ := cmd.Flags().GetString("bend-axis")
		body["bend_axis"] = value
	}
	if cmd.Flags().Changed("auto-polycount") {
		value, _ := cmd.Flags().GetBool("auto-polycount")
		body["auto_polycount"] = value
	}
	if cmd.Flags().Changed("add-low-poly") {
		value, _ := cmd.Flags().GetBool("add-low-poly")
		body["add_low_poly"] = value
	}
	if cmd.Flags().Changed("include-fingers") {
		value, _ := cmd.Flags().GetBool("include-fingers")
		body["include_fingers"] = value
	}
	if cmd.Flags().Changed("keep-texture") {
		value, _ := cmd.Flags().GetBool("keep-texture")
		body["keep_texture"] = value
	}
	if cmd.Flags().Changed("should-generate-model") {
		value, _ := cmd.Flags().GetBool("should-generate-model")
		body["should_generate_model"] = value
	}
	if cmd.Flags().Changed("remove-base") {
		value, _ := cmd.Flags().GetBool("remove-base")
		body["remove_base"] = value
	}
	if cmd.Flags().Changed("color-mapping") {
		value, _ := cmd.Flags().GetBool("color-mapping")
		body["color_mapping"] = value
	}
	if cmd.Flags().Changed("thumbnail-resolution") {
		value, _ := cmd.Flags().GetInt("thumbnail-resolution")
		body["thumbnail_resolution"] = value
	}
	if cmd.Flags().Changed("mesh-resolution") {
		value, _ := cmd.Flags().GetInt("mesh-resolution")
		body["mesh_resolution"] = value
	}
	if cmd.Flags().Changed("size-mm") {
		value, _ := cmd.Flags().GetFloat64("size-mm")
		body["size_mm"] = value
	}
	if cmd.Flags().Changed("carving-depth-mm") {
		value, _ := cmd.Flags().GetFloat64("carving-depth-mm")
		body["carving_depth_mm"] = value
	}
	if cmd.Flags().Changed("base-thickness-mm") {
		value, _ := cmd.Flags().GetFloat64("base-thickness-mm")
		body["base_thickness_mm"] = value
	}
	if cmd.Flags().Changed("removal-threshold") {
		value, _ := cmd.Flags().GetFloat64("removal-threshold")
		body["removal_threshold"] = value
	}
	if cmd.Flags().Changed("bend-angle") {
		value, _ := cmd.Flags().GetFloat64("bend-angle")
		body["bend_angle"] = value
	}
	if cmd.Flags().Changed("low-poly-target-formats") {
		value, _ := cmd.Flags().GetStringSlice("low-poly-target-formats")
		body["low_poly_target_formats"] = value
	}
	if cmd.Flags().Changed("selection-face-indices") {
		value, _ := cmd.Flags().GetIntSlice("selection-face-indices")
		body["selection_face_indices"] = value
	}
	if cmd.Flags().Changed("video-url") || cmd.Flags().Changed("video-file") {
		value, _ := cmd.Flags().GetString("video-url")
		if cmd.Flags().Changed("video-file") {
			value, _ = cmd.Flags().GetString("video-file")
		}
		uri, err := resolveVideoInput(value)
		if err != nil {
			return err
		}
		body["video_url"] = uri
	}
	return nil
}

func resolveVideoInput(value string) (string, error) {
	if strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "data:") {
		return value, nil
	}
	mime := ""
	switch strings.ToLower(filepath.Ext(value)) {
	case ".mp4":
		mime = "video/mp4"
	case ".mov":
		mime = "video/quicktime"
	case ".avi":
		mime = "video/x-msvideo"
	default:
		return "", fmt.Errorf("video must be an MP4, MOV, or AVI file")
	}
	info, err := os.Stat(value)
	if err != nil {
		return "", err
	}
	if info.Size() > 200000000 {
		return "", fmt.Errorf("video exceeds the 200 MB API limit")
	}
	data, err := os.ReadFile(value)
	if err != nil {
		return "", err
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
