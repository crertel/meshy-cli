package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/crertel/meshy-cli/internal/cli"
	"github.com/crertel/meshy-cli/internal/store"
)

func executeV2(t *testing.T, url string, args ...string) (string, error) {
	t.Helper()
	var output bytes.Buffer
	app := &cli.App{Print: &cli.Printer{Out: &output, Err: io.Discard}}
	full := append([]string{"--api-key", "k", "--base-url", url, "--db", filepath.Join(t.TempDir(), "test.db"), "--json"}, args...)
	err := cli.ExecuteWithApp(app, full)
	return output.String(), err
}

func TestV2CreateCommands(t *testing.T) {
	for _, test := range []struct {
		name, path string
		args       []string
		want       map[string]any
		absent     []string
	}{
		{"image", "image-to-3d", []string{"--profile", "game-hero", "image-to-3d", "create", "--image-url", "https://example.com/a.png", "--ai-model", "meshy-t3-preview", "--auto-polycount", "--texture-model", "meshy-n1", "--enable-pbr=false"},
			map[string]any{"ai_model": "meshy-t3-preview", "texture_model": "meshy-n1", "auto_polycount": true, "enable_pbr": false}, []string{"reference_image_urls", "target_polycount"}},
		{"low-poly", "image-to-3d", []string{"image-to-3d", "create", "--image-url", "https://example.com/a.png", "--ai-model", "meshy-7.5", "--add-low-poly", "--low-poly-detail", "high", "--low-poly-target-formats", "obj,fbx", "--thumbnail-resolution", "1024"},
			map[string]any{"add_low_poly": true, "low_poly_detail": "high", "low_poly_target_formats": []any{"obj", "fbx"}, "thumbnail_resolution": float64(1024), "texture_model": "meshy-7"}, []string{"reference_image_urls"}},
		{"retexture", "retexture", []string{"--profile", "cinema", "retexture", "create", "--input-task-id", "src", "--text-style-prompt", "bronze", "--enable-original-uv", "--texture-model", "meshy-7"},
			map[string]any{"texture_prompt": "bronze", "uv_mode": "preserve", "texture_model": "meshy-7", "target_formats": []any{"glb", "fbx"}}, []string{"ai_model", "should_remesh", "target_polycount", "text_style_prompt", "enable_original_uv"}},
		{"remesh", "remesh", []string{"--profile", "game-hero", "remesh", "create", "--input-task-id", "src", "--target-polycount", "8000"},
			map[string]any{"target_polycount": float64(8000)}, []string{"ai_model", "should_remesh", "enable_pbr", "texture_model"}},
		{"image-alias", "image-to-image", []string{"--profile", "cinema", "image-to-image", "create", "--image-url", "https://example.com/a.png", "--prompt", "make it blue", "--ai-model", "gpt-image-2-6-flare", "--remove-background=false"},
			map[string]any{"reference_image_urls": []any{"https://example.com/a.png"}, "background": "opaque"}, []string{"image_url", "remove_background", "target_polycount", "should_remesh", "texture_model"}},
		{"model-edit", "model-edit", []string{"--profile", "game-hero", "model-edit", "create", "--input-task-id", "src", "--prompt", "longer ears", "--selection-face-indices", "0,3,5"},
			map[string]any{"selection_face_indices": []any{float64(0), float64(3), float64(5)}}, []string{"ai_model", "target_polycount", "texture_model"}},
		{"rig-check", "rigging/check", []string{"rigging-check", "create", "--input-task-id", "src"},
			map[string]any{"input_task_id": "src"}, nil},
		{"rig", "rigging", []string{"--profile", "game-hero", "rigging", "create", "--input-task-id", "src", "--skeleton-template", "ue5_mannequin", "--include-fingers"},
			map[string]any{"skeleton_template": "ue5_mannequin", "include_fingers": true}, []string{"ai_model", "target_polycount", "texture_model", "enable_pbr"}},
		{"video", "video-to-motion", []string{"video-to-motion", "create", "--video-url", "https://example.com/move.mp4"},
			map[string]any{"video_url": "https://example.com/move.mp4"}, nil},
		{"relief", "relief", []string{"--profile", "print", "relief", "create", "--image-url", "https://example.com/a.png", "--variant", "high", "--should-generate-model=false", "--carving-depth-mm", "0", "--base-thickness-mm", "0", "--color-mapping"},
			map[string]any{"variant": "high", "should_generate_model": false, "carving_depth_mm": float64(0), "base_thickness_mm": float64(0), "color_mapping": true}, []string{"ai_model", "target_polycount", "should_remesh", "texture_model", "reference_image_urls"}},
		{"split", "print/split", []string{"--profile", "game-hero", "print", "split", "create", "--input-task-id", "src", "--keep-texture"},
			map[string]any{"keep_texture": true}, []string{"ai_model", "target_polycount", "should_remesh", "enable_pbr"}},
		{"print-formats", "text-to-3d", []string{"--profile", "print", "text-to-3d", "create", "--prompt", "a mug", "--alpha-thumbnail"},
			map[string]any{"target_formats": []any{"stl", "glb"}, "texture_model": "meshy-7", "alpha_thumbnail": true}, []string{"mode", "preview_task_id"}},
		{"super-lowpoly", "text-to-3d", []string{"--profile", "super-lowpoly", "text-to-3d", "create", "--prompt", "a crate"},
			map[string]any{"ai_model": "meshy-t2", "target_polycount": float64(4000), "texture_model": "meshy-7", "enable_pbr": true, "target_formats": []any{"glb"}}, []string{"topology", "should_remesh"}},
		{"super-remesh", "remesh", []string{"--profile", "super-lowpoly", "remesh", "create", "--input-task-id", "src"},
			map[string]any{"target_polycount": float64(4000), "target_formats": []any{"glb"}}, []string{"ai_model", "topology", "should_remesh", "texture_model", "enable_pbr"}},
		{"super-multi", "multi-image-to-3d", []string{"--profile", "super-lowpoly", "multi-image-to-3d", "create", "--image-urls", "https://example.com/a.png"},
			map[string]any{"texture_model": "meshy-7", "enable_pbr": true, "target_polycount": float64(4000), "target_formats": []any{"glb"}}, []string{"ai_model", "topology", "should_remesh"}},
		{"smart-topology", "text-to-3d", []string{"--profile", "smart-topology", "text-to-3d", "create", "--prompt", "a crate"},
			map[string]any{"ai_model": "meshy-t2.5", "target_polycount": float64(15000), "texture_model": "meshy-7", "enable_pbr": true, "target_formats": []any{"glb"}}, []string{"topology", "should_remesh"}},
		{"quad", "image-to-3d", []string{"--profile", "quad", "image-to-3d", "create", "--image-url", "https://example.com/a.png"},
			map[string]any{"ai_model": "meshy-t3-preview", "topology": "quad", "target_polycount": float64(7500), "texture_model": "meshy-7", "enable_pbr": true, "target_formats": []any{"glb"}}, []string{"should_remesh"}},
		{"game-lowpoly", "text-to-3d", []string{"--profile", "game-lowpoly", "text-to-3d", "create", "--prompt", "a crate"},
			map[string]any{"ai_model": "meshy-7.5", "should_remesh": true, "target_polycount": float64(30000), "texture_model": "meshy-7", "enable_pbr": true, "target_formats": []any{"glb"}}, []string{"topology"}},
		{"quad-remesh", "remesh", []string{"--profile", "quad", "remesh", "create", "--input-task-id", "src"},
			map[string]any{"topology": "quad", "target_polycount": float64(7500), "target_formats": []any{"glb"}}, []string{"ai_model", "should_remesh", "texture_model", "enable_pbr"}},
		{"smart-remesh", "remesh", []string{"--profile", "smart-topology", "remesh", "create", "--input-task-id", "src"},
			map[string]any{"target_polycount": float64(15000), "target_formats": []any{"glb"}}, []string{"ai_model", "topology", "should_remesh", "texture_model", "enable_pbr"}},
		{"smart-multi", "multi-image-to-3d", []string{"--profile", "smart-topology", "multi-image-to-3d", "create", "--image-urls", "https://example.com/a.png"},
			map[string]any{"texture_model": "meshy-7", "enable_pbr": true, "target_polycount": float64(15000), "target_formats": []any{"glb"}}, []string{"ai_model", "topology", "should_remesh"}},
		{"quad-multi", "multi-image-to-3d", []string{"--profile", "quad", "multi-image-to-3d", "create", "--image-urls", "https://example.com/a.png"},
			map[string]any{"topology": "quad", "texture_model": "meshy-7", "enable_pbr": true, "target_polycount": float64(7500)}, []string{"ai_model", "should_remesh"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/openapi/v2/"+test.path {
					t.Errorf("route: %s %s", r.Method, r.URL.Path)
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				for key, want := range test.want {
					if !reflect.DeepEqual(body[key], want) {
						t.Errorf("%s=%#v, want %#v (body=%#v)", key, body[key], want, body)
					}
				}
				for _, key := range test.absent {
					if _, exists := body[key]; exists {
						t.Errorf("unexpected %s in %#v", key, body)
					}
				}
				w.WriteHeader(http.StatusAccepted)
				fmt.Fprint(w, `{"id":"new-id","status":"PENDING","output":null}`)
			}))
			defer srv.Close()
			output, err := executeV2(t, srv.URL, test.args...)
			if err != nil || !strings.Contains(output, "new-id") {
				t.Fatalf("output=%s error=%v", output, err)
			}
		})
	}
}

func TestV2ConflictsFailBeforeCreatingTask(t *testing.T) {
	for _, args := range [][]string{
		{"retexture", "create", "--input-task-id", "src", "--model-url", "https://example.com/model.glb"},
		{"image-to-3d", "create", "--auto-polycount", "--target-polycount", "1000"},
		{"text-to-3d", "create", "--texture-prompt", "gold", "--texture-image-url", "https://example.com/gold.png"},
		{"retexture", "create", "--enable-original-uv", "--uv-mode", "auto"},
		{"remesh", "create", "--convert-format-only"},
		{"rigging", "create", "--texture-image-url", "https://example.com/a.png"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("invalid request reached API") }))
			defer srv.Close()
			if _, err := executeV2(t, srv.URL, args...); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestLocalVideoInput(t *testing.T) {
	video := filepath.Join(t.TempDir(), "move.mp4")
	if err := os.WriteFile(video, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["video_url"] != "data:video/mp4;base64,dmlkZW8=" {
			t.Errorf("body=%#v", body)
		}
		fmt.Fprint(w, `{"id":"video-task","status":"PENDING"}`)
	}))
	defer srv.Close()
	if _, err := executeV2(t, srv.URL, "video-to-motion", "create", "--video-file", video); err != nil {
		t.Fatal(err)
	}
}

func TestPreviouslyTrackedTasksUseV2(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertTask(store.TrackedTask{ID: "old", Resource: "image-to-3d", RemotePath: "/openapi/v1/image-to-3d/old", Status: "PENDING"}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/openapi/v2/tasks/old" {
			t.Errorf("route=%s", r.URL.Path)
		}
		fmt.Fprint(w, `{"id":"old","status":"SUCCEEDED","output":null}`)
	}))
	defer srv.Close()
	app := &cli.App{Store: st, Print: &cli.Printer{Out: io.Discard, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{"--api-key", "k", "--base-url", srv.URL, "tasks", "check"}); err != nil {
		t.Fatal(err)
	}
	task, _, err := st.GetTask("old")
	if err != nil || task.Status != "SUCCEEDED" {
		t.Fatalf("task=%+v err=%v", task, err)
	}
}

func TestV2DownloadKeepsDetailedAndLowPolyFiles(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("GET /openapi/v2/tasks/model", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "model", "status": "SUCCEEDED",
			"output": map[string]any{
				"model_urls": map[string]any{"glb": srv.URL + "/main.glb"},
				"low_poly":   map[string]any{"id": "low", "status": "SUCCEEDED", "model_urls": map[string]any{"glb": srv.URL + "/low.glb"}},
			},
		})
	})
	mux.HandleFunc("GET /main.glb", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "MAIN") })
	mux.HandleFunc("GET /low.glb", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "LOW") })
	dir := t.TempDir()
	output, err := executeV2(t, srv.URL, "image-to-3d", "download", "model", "--format", "glb", "--name", "hero", "-o", dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"hero-model.glb": "MAIN", "hero-low_poly_glb.glb": "LOW"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatalf("%s content=%q err=%v output=%s", name, data, err, output)
		}
	}
}

func TestEZUsesValidV2Defaults(t *testing.T) {
	for _, workflow := range []string{"image-to-3d", "retexture", "remesh", "print-repair", "image-to-image"} {
		t.Run(workflow, func(t *testing.T) {
			mux := http.NewServeMux()
			srv := httptest.NewServer(mux)
			defer srv.Close()
			path := workflow
			if workflow == "print-repair" {
				path = "print/repair"
			}
			mux.HandleFunc("POST /openapi/v2/"+path, func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				if workflow == "retexture" || workflow == "remesh" || workflow == "print-repair" {
					for _, key := range []string{"ai_model", "should_remesh"} {
						if _, exists := body[key]; exists {
							t.Errorf("invalid %s defaults: %#v", workflow, body)
						}
					}
				}
				if workflow == "image-to-3d" || workflow == "retexture" {
					if body["texture_model"] != "meshy-7" || body["enable_pbr"] != true {
						t.Errorf("texture defaults: %#v", body)
					}
				}
				if workflow == "image-to-image" {
					if body["ai_model"] != "nano-banana" {
						t.Errorf("image model: %#v", body)
					}
					if _, exists := body["enable_pbr"]; exists {
						t.Errorf("image has PBR: %#v", body)
					}
				}
				fmt.Fprint(w, `{"id":"ez-task","status":"PENDING"}`)
			})
			mux.HandleFunc("GET /openapi/v2/tasks/ez-task", func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, `{"id":"ez-task","status":"SUCCEEDED","output":{}}`)
			})
			args := []string{"--profile", "game-hero", "ez", workflow, "--no-download", "-o", t.TempDir()}
			if workflow == "image-to-3d" || workflow == "image-to-image" {
				args = append(args, "--image-url", "https://example.com/image.png")
			} else {
				args = append(args, "--input-task-id", "src")
			}
			if workflow == "image-to-image" {
				args = append(args, "--prompt", "blue")
			}
			if _, err := executeV2(t, srv.URL, args...); err != nil {
				t.Fatal(err)
			}
		})
	}
}
