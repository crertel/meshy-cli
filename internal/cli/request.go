package cli

import (
	"fmt"
	"strings"

	"github.com/crertel/meshy-cli/internal/api"
)

// prepareRequest translates supported legacy options before applying defaults.
// Explicit values always win. Unknown JSON fields remain available for new API features.
func prepareRequest(res api.Resource, body map[string]any, profile *Profile, formats []string) error {
	if res.Legacy() {
		return nil
	}
	rename := func(old, next string) error {
		if value, ok := body[old]; ok {
			if _, exists := body[next]; exists {
				return fmt.Errorf("send only %s, not both %s and %s", next, old, next)
			}
			body[next] = value
			delete(body, old)
		}
		return nil
	}
	if res.Name == "image-to-image" {
		if image, exists := body["image_url"]; exists {
			if _, set := body["reference_image_urls"]; set {
				return fmt.Errorf("use image-url or reference-image-urls, not both")
			}
			body["reference_image_urls"] = []any{image}
			delete(body, "image_url")
		}
	}
	mode, _ := body["mode"].(string)
	legacyText := res.Name == "text-to-3d" && (mode == "preview" || mode == "refine")
	if res.Name == "retexture" {
		for _, pair := range [][2]string{{"text_style_prompt", "texture_prompt"}, {"image_style_url", "texture_image_url"}, {"ai_model", "texture_model"}} {
			if err := rename(pair[0], pair[1]); err != nil {
				return err
			}
		}
		if body["texture_model"] == "latest" {
			body["texture_model"] = "meshy-7"
		}
		if value, ok := body["enable_original_uv"]; ok {
			if _, exists := body["uv_mode"]; exists {
				return fmt.Errorf("send only uv_mode, not enable_original_uv as well")
			}
			body["uv_mode"] = "regenerate"
			if value == true {
				body["uv_mode"] = "preserve"
			}
			delete(body, "enable_original_uv")
		}
	}
	if res.Name == "image-to-3d" {
		if value, ok := body["model_type"]; ok {
			switch value {
			case "standard":
			case "smart-topology":
				if _, set := body["ai_model"]; !set {
					body["ai_model"] = "meshy-t2.5"
				}
			default:
				return fmt.Errorf("model_type %v is unavailable; select a current --ai-model", value)
			}
			delete(body, "model_type")
		}
	}
	if res.Name == "text-to-image" || res.Name == "image-to-image" {
		if value, ok := body["remove_background"]; ok {
			if _, exists := body["background"]; exists {
				return fmt.Errorf("send only background, not remove_background as well")
			}
			body["background"] = "opaque"
			if value == true {
				body["background"] = "transparent"
			}
			delete(body, "remove_background")
		}
	}
	if res.Name != "text-to-3d" {
		delete(body, "alpha_thumbnail")
	}
	if res.Name == "rigging" {
		if _, exists := body["texture_image_url"]; exists {
			return fmt.Errorf("rigging v2 uses the model's embedded textures; omit --texture-image-url")
		}
	}
	if res.Name == "remesh" {
		for _, field := range []string{"convert_format_only", "resize_height", "resize_longest_side", "origin_at", "auto_size"} {
			if _, exists := body[field]; exists {
				return fmt.Errorf("remesh v2 no longer accepts %s; use convert or resize", field)
			}
		}
	}

	if profile != nil {
		defaults := map[string]any{}
		ApplyProfileToBody(defaults, *profile)
		if res.Name == "retexture" && profile.TextureModel == "" {
			switch profile.AIModel {
			case "meshy-7", "meshy-n1", "meshy-6-lite":
				defaults["texture_model"] = profile.AIModel
			}
		}
		if legacyText && mode == "refine" {
			defaults["ai_model"] = profile.TextureModel
			if profile.TextureModel == "" {
				defaults["ai_model"] = "meshy-7"
			}
			delete(defaults, "texture_model")
		}
		for key, value := range defaults {
			if _, exists := body[key]; exists {
				continue
			}
			if key == "target_polycount" && body["auto_polycount"] == true {
				continue
			}
			if key == "ai_model" && res.Group == "image" {
				model, _ := value.(string)
				if model == "latest" || strings.HasPrefix(model, "meshy-") {
					continue
				}
			}
			// Multi-Image to 3D accepts ai_model, but not Smart Topology ids.
			if key == "ai_model" && res.Name == "multi-image-to-3d" {
				model, _ := value.(string)
				if smartTopologyModel(model) {
					continue
				}
			}
			if legacyText && (key == "texture_model" || (mode == "preview" && (key == "enable_pbr" || key == "should_texture"))) {
				continue
			}
			if acceptsField(res.Name, key) {
				body[key] = value
			}
		}
	}
	if acceptsField(res.Name, "texture_model") && !legacyText {
		if _, exists := body["texture_model"]; !exists && body["should_texture"] != false {
			body["texture_model"] = "meshy-7"
		}
	}
	if acceptsField(res.Name, "target_formats") {
		if _, exists := body["target_formats"]; !exists {
			requested := formats
			if len(requested) == 0 && profile != nil {
				requested = profile.DownloadFormats
			}
			var targets []string
			for _, format := range api.ParseFormatList(requested) {
				switch format {
				case "glb", "fbx", "obj", "stl", "usdz", "3mf", "blend":
					targets = append(targets, format)
				}
			}
			if len(targets) > 0 {
				body["target_formats"] = targets
			}
		}
	}
	for _, pair := range [][2]string{{"input_task_id", "model_url"}, {"texture_prompt", "texture_image_url"}, {"auto_polycount", "target_polycount"}} {
		_, first := body[pair[0]]
		_, second := body[pair[1]]
		if pair[0] == "auto_polycount" {
			first = body[pair[0]] == true
		}
		if first && second {
			return fmt.Errorf("send only one of %s and %s", strings.ReplaceAll(pair[0], "_", "-"), strings.ReplaceAll(pair[1], "_", "-"))
		}
	}
	return nil
}

// smartTopologyModel reports geometry models Multi-Image to 3D rejects.
func smartTopologyModel(model string) bool {
	switch model {
	case "meshy-t2", "meshy-t2.5", "meshy-t3-preview", "meshy-smart-topology-latest":
		return true
	default:
		return false
	}
}
