package api

import "strings"

// Resource describes a Meshy async task resource family.
type Resource struct {
	// Name is the CLI subcommand name (e.g. "image-to-3d").
	Name string
	// Group is a logical family for help (generation, postprocess, image, print, creative-lab).
	Group string
	// Description is short help text.
	Description string
	// Path is the collection path (e.g. /openapi/v2/image-to-3d).
	Path string
	// CreateModes lists special create modes (preview/refine) for dual-mode endpoints.
	// Empty means a single create verb.
	CreateModes []string
	// HasList is false when the collection has no GET list endpoint.
	HasList bool
	// HasDelete indicates DELETE is supported.
	HasDelete bool
}

// TaskPath returns path for a specific task id.
func (r Resource) TaskPath(id string) string {
	if !r.Legacy() {
		return "/openapi/v2/tasks/" + id
	}
	return r.Path + "/" + id
}

// StreamPath returns SSE stream path for a task id.
func (r Resource) StreamPath(id string) string {
	return r.TaskPath(id) + "/stream"
}

// Legacy reports whether this resource uses the separate Creative Lab API.
func (r Resource) Legacy() bool { return strings.Contains(r.Path, "/creative-lab/") }

// TaskType is the v2 list filter, which differs from some create paths.
func (r Resource) TaskType() string {
	switch r.Name {
	case "rigging":
		return "rig"
	case "rigging-check":
		return "rig-check"
	case "animation":
		return "animate"
	}
	return r.Name
}

// AllResources is the Meshy API resource map exposed by the CLI.
var AllResources = []Resource{
	// 3D generation
	{
		Name: "text-to-3d", Group: "generation",
		Description: "Generate a textured or untextured 3D model from text",
		Path:        "/openapi/v2/text-to-3d",
		CreateModes: []string{"preview", "refine"}, // Deprecated compatibility commands.
		HasList:     true, HasDelete: true,
	},
	{
		Name: "image-to-3d", Group: "generation",
		Description: "Generate 3D models from a single image",
		Path:        "/openapi/v2/image-to-3d",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "multi-image-to-3d", Group: "generation",
		Description: "Generate 3D models from multiple images",
		Path:        "/openapi/v2/multi-image-to-3d",
		HasList:     true, HasDelete: true,
	},
	// Post-processing
	{
		Name: "remesh", Group: "postprocess",
		Description: "Remesh / re-export existing models",
		Path:        "/openapi/v2/remesh",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "convert", Group: "postprocess",
		Description: "Convert models between formats",
		Path:        "/openapi/v2/convert",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "resize", Group: "postprocess",
		Description: "Resize models to physical dimensions",
		Path:        "/openapi/v2/resize",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "uv-unwrap", Group: "postprocess",
		Description: "Generate clean UV layouts",
		Path:        "/openapi/v2/uv-unwrap",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "retexture", Group: "postprocess",
		Description: "Apply new textures via text or image",
		Path:        "/openapi/v2/retexture",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "rigging", Group: "postprocess",
		Description: "Add a biped or quadruped skeleton to a character",
		Path:        "/openapi/v2/rigging",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "animation", Group: "postprocess",
		Description: "Apply library or text-to-motion clips to a rigged character",
		Path:        "/openapi/v2/animations",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "text-to-motion", Group: "postprocess",
		Description: "Generate a motion clip (FBX or BVH) from a text prompt",
		Path:        "/openapi/v2/text-to-motion",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "model-edit", Group: "postprocess", Description: "Reshape a model with a prompt",
		Path: "/openapi/v2/model-edit", HasList: true, HasDelete: true,
	},
	{
		Name: "rigging-check", Group: "postprocess", Description: "Check whether a model can be rigged and animated",
		Path: "/openapi/v2/rigging/check", HasList: true, HasDelete: true,
	},
	{
		Name: "video-to-motion", Group: "postprocess", Description: "Extract a motion clip from a video",
		Path: "/openapi/v2/video-to-motion", HasList: true, HasDelete: true,
	},
	{
		Name: "relief", Group: "generation", Description: "Turn a photo into a bas-relief model and depth map",
		Path: "/openapi/v2/relief", HasList: true, HasDelete: true,
	},
	// 2D
	{
		Name: "text-to-image", Group: "image",
		Description: "Generate images from text prompts",
		Path:        "/openapi/v2/text-to-image",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "image-to-image", Group: "image",
		Description: "Transform images via prompt guidance",
		Path:        "/openapi/v2/image-to-image",
		HasList:     true, HasDelete: true,
	},
	// 3D printing
	{
		Name: "print-multi-color", Group: "print",
		Description: "Convert models to multi-color 3MF for printing",
		Path:        "/openapi/v2/print/multi-color",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "print-analyze", Group: "print",
		Description: "Analyze FDM printability (free)",
		Path:        "/openapi/v2/print/analyze",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "print-repair", Group: "print",
		Description: "Repair models for FDM printability",
		Path:        "/openapi/v2/print/repair",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "print-split", Group: "print",
		Description: "Split a Meshy 6/7 model into printable parts",
		Path:        "/openapi/v2/print/split",
		HasList:     true, HasDelete: true,
	},
	// Creative Lab
	{
		Name: "cl-keychain-prototype", Group: "creative-lab",
		Description: "Creative Lab keychain: prototype concept image",
		Path:        "/openapi/creative-lab/keychain/v1/prototype",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-keychain-build", Group: "creative-lab",
		Description: "Creative Lab keychain: build 3D mesh",
		Path:        "/openapi/creative-lab/keychain/v1/build",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-fridge-magnet-prototype", Group: "creative-lab",
		Description: "Creative Lab fridge magnet: prototype",
		Path:        "/openapi/creative-lab/fridge-magnet/v1/prototype",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-fridge-magnet-build", Group: "creative-lab",
		Description: "Creative Lab fridge magnet: build",
		Path:        "/openapi/creative-lab/fridge-magnet/v1/build",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-figure-prototype", Group: "creative-lab",
		Description: "Creative Lab figure: prototype",
		Path:        "/openapi/creative-lab/figure/v1/prototype",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-figure-build", Group: "creative-lab",
		Description: "Creative Lab figure: build",
		Path:        "/openapi/creative-lab/figure/v1/build",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-vinyl-figure-prototype", Group: "creative-lab",
		Description: "Creative Lab vinyl figure: prototype",
		Path:        "/openapi/creative-lab/vinyl-figure/v1/prototype",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-vinyl-figure-build", Group: "creative-lab",
		Description: "Creative Lab vinyl figure: build",
		Path:        "/openapi/creative-lab/vinyl-figure/v1/build",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-lamp-prototype", Group: "creative-lab",
		Description: "Creative Lab lamp: prototype",
		Path:        "/openapi/creative-lab/lamp/v1/prototype",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-lamp-build", Group: "creative-lab",
		Description: "Creative Lab lamp: build",
		Path:        "/openapi/creative-lab/lamp/v1/build",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-brick-figure-prototype", Group: "creative-lab",
		Description: "Creative Lab brick figure: prototype",
		Path:        "/openapi/creative-lab/brick-figure/v1/prototype",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-brick-figure-build", Group: "creative-lab",
		Description: "Creative Lab brick figure: build",
		Path:        "/openapi/creative-lab/brick-figure/v1/build",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-keycap-prototype", Group: "creative-lab",
		Description: "Creative Lab keycap: prototype",
		Path:        "/openapi/creative-lab/keycap/v1/prototype",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-keycap-build", Group: "creative-lab",
		Description: "Creative Lab keycap: build",
		Path:        "/openapi/creative-lab/keycap/v1/build",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-fidget-pixel-prototype", Group: "creative-lab",
		Description: "Creative Lab fidget pixel: prototype",
		Path:        "/openapi/creative-lab/fidget-pixel/v1/prototype",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-fidget-pixel-build", Group: "creative-lab",
		Description: "Creative Lab fidget pixel: build",
		Path:        "/openapi/creative-lab/fidget-pixel/v1/build",
		HasList:     true, HasDelete: true,
	},
	{
		Name: "cl-fidget-collapsible", Group: "creative-lab",
		Description: "Creative Lab collapsible fidget (single-stage photo to STL/GLB)",
		Path:        "/openapi/creative-lab/fidget-collapsible/v1",
		HasList:     true, HasDelete: true,
	},
}

// ResourceByName looks up a resource definition.
func ResourceByName(name string) (Resource, bool) {
	for _, r := range AllResources {
		if r.Name == name {
			return r, true
		}
	}
	return Resource{}, false
}
