package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/crertel/meshy-cli/internal/api"
	"github.com/spf13/pflag"
)

const openAPILiveURL = "https://docs.meshy.ai/api/v2/openapi.json"

func TestCreateFlagsFollowRequestFields(t *testing.T) {
	app := &App{}
	for _, res := range api.AllResources {
		if res.Legacy() {
			continue
		}
		cmd := app.createPlainCmd(res)
		fields := map[string]bool{}
		for _, field := range strings.Fields(requestFields[res.Name]) {
			fields[field] = true
			flag := flagForField(field)
			if cmd.Flags().Lookup(flag) == nil {
				t.Errorf("%s missing --%s for %s", res.Name, flag, field)
			}
		}
		cmd.Flags().VisitAll(func(flag *pflag.Flag) {
			if createBookkeeping(flag.Name) || companionFlag(flag.Name, fields) || aliasOn(res.Name, flag.Name) {
				return
			}
			field := strings.ReplaceAll(flag.Name, "-", "_")
			if !fields[field] {
				t.Errorf("%s advertises --%s", res.Name, flag.Name)
			}
		})
	}
}

func TestCreativeLabCreateFlagsStayOnTheirProducts(t *testing.T) {
	app := &App{}
	keycap := app.createPlainCmd(mustResource(t, "cl-keycap-build"))
	if keycap.Flags().Lookup("candidate-id") == nil || keycap.Flags().Lookup("shape") != nil || keycap.Flags().Lookup("ai-model") != nil {
		t.Fatalf("keycap build flags = %s", flagNames(keycap.Flags()))
	}
	pixel := app.createPlainCmd(mustResource(t, "cl-fidget-pixel-build"))
	if pixel.Flags().Lookup("shape") == nil || pixel.Flags().Lookup("candidate-id") != nil {
		t.Fatalf("fidget-pixel build flags = %s", flagNames(pixel.Flags()))
	}
	proto := app.createPlainCmd(mustResource(t, "cl-fidget-pixel-prototype"))
	if proto.Flags().Lookup("pixel-type") == nil || proto.Flags().Lookup("shape") != nil {
		t.Fatalf("fidget-pixel prototype flags = %s", flagNames(proto.Flags()))
	}
	image := app.createPlainCmd(mustResource(t, "image-to-3d"))
	for _, absent := range []string{"prompt", "video-url", "carving-mode", "shape", "task-name"} {
		if image.Flags().Lookup(absent) != nil {
			t.Errorf("image-to-3d advertises --%s", absent)
		}
	}
}

func TestPinnedOpenAPIMatchesCLI(t *testing.T) {
	spec := readOpenAPI(t, filepath.Join("..", "api", "testdata", "openapi-v2.json"))
	posts, err := postFields(spec)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, res := range api.AllResources {
		if res.Legacy() {
			continue
		}
		path := strings.TrimPrefix(res.Path, "/openapi")
		fields, ok := posts[path]
		if !ok {
			t.Errorf("%s path %s is not a POST in the pinned OpenAPI spec", res.Name, path)
			continue
		}
		seen[path] = true
		got := strings.Fields(requestFields[res.Name])
		slices.Sort(got)
		if !slices.Equal(got, fields) {
			t.Errorf("%s fields\n cli: %s\n spec: %s", res.Name, strings.Join(got, " "), strings.Join(fields, " "))
		}
	}
	for path := range posts {
		if !seen[path] {
			t.Errorf("pinned POST %s has no CLI resource", path)
		}
	}
}

func TestPinnedOpenAPIMatchesLive(t *testing.T) {
	if os.Getenv("MESHY_CHECK_OPENAPI") != "1" {
		t.Skip("set MESHY_CHECK_OPENAPI=1 to compare the pin with " + openAPILiveURL)
	}
	pinned := readOpenAPI(t, filepath.Join("..", "api", "testdata", "openapi-v2.json"))
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(openAPILiveURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %s", openAPILiveURL, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var live map[string]any
	if err := json.Unmarshal(body, &live); err != nil {
		t.Fatal(err)
	}
	want, err := openAPIDigest(pinned)
	if err != nil {
		t.Fatal(err)
	}
	got, err := openAPIDigest(live)
	if err != nil {
		t.Fatal(err)
	}
	if want != got {
		t.Fatalf("pinned OpenAPI drifted from %s\nupdate internal/api/testdata/openapi-v2.json from that document and adjust request fields", openAPILiveURL)
	}
}

func flagForField(field string) string {
	if field == "post_process" {
		return "post-process-operation"
	}
	return strings.ReplaceAll(field, "_", "-")
}

func createBookkeeping(name string) bool {
	switch name {
	case "body", "body-file", "sync", "wait", "download", "output", "format", "textures", "name", "pre", "post":
		return true
	default:
		return false
	}
}

func companionFlag(name string, fields map[string]bool) bool {
	switch name {
	case "image-file":
		return fields["image_url"]
	case "image-files":
		return fields["image_urls"]
	case "texture-image-file":
		return fields["texture_image_url"]
	case "texture-image-files":
		return fields["texture_image_urls"]
	case "multiview-image-files":
		return fields["multiview_image_urls"]
	case "video-file":
		return fields["video_url"]
	case "post-process-operation", "post-process-fps":
		return fields["post_process"]
	default:
		return false
	}
}

func mustResource(t *testing.T, name string) api.Resource {
	t.Helper()
	res, ok := api.ResourceByName(name)
	if !ok {
		t.Fatalf("missing resource %s", name)
	}
	return res
}

func flagNames(set *pflag.FlagSet) string {
	var names []string
	set.VisitAll(func(flag *pflag.Flag) { names = append(names, flag.Name) })
	slices.Sort(names)
	return strings.Join(names, " ")
}

func readOpenAPI(t *testing.T, path string) map[string]any {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err := json.Unmarshal(body, &spec); err != nil {
		t.Fatal(err)
	}
	return spec
}

func postFields(spec map[string]any) (map[string][]string, error) {
	paths, _ := spec["paths"].(map[string]any)
	out := map[string][]string{}
	for path, raw := range paths {
		item, _ := raw.(map[string]any)
		post, ok := item["post"].(map[string]any)
		if !ok {
			continue
		}
		fields, err := schemaProperties(spec, post)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		slices.Sort(fields)
		out[path] = fields
	}
	return out, nil
}

func schemaProperties(spec map[string]any, post map[string]any) ([]string, error) {
	body, _ := post["requestBody"].(map[string]any)
	content, _ := body["content"].(map[string]any)
	media, _ := content["application/json"].(map[string]any)
	schema, _ := media["schema"].(map[string]any)
	if schema == nil {
		return nil, fmt.Errorf("missing request schema")
	}
	if ref, _ := schema["$ref"].(string); ref != "" {
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		components, _ := spec["components"].(map[string]any)
		schemas, _ := components["schemas"].(map[string]any)
		schema, _ = schemas[name].(map[string]any)
		if schema == nil {
			return nil, fmt.Errorf("unresolved schema %s", ref)
		}
	}
	props, _ := schema["properties"].(map[string]any)
	fields := make([]string, 0, len(props))
	for name := range props {
		fields = append(fields, name)
	}
	return fields, nil
}

func openAPIDigest(spec map[string]any) (string, error) {
	paths, _ := spec["paths"].(map[string]any)
	type entry struct {
		Path    string   `json:"path"`
		Methods []string `json:"methods"`
		Fields  []string `json:"fields,omitempty"`
	}
	doc := make([]entry, 0, len(paths))
	for path, raw := range paths {
		item, _ := raw.(map[string]any)
		var methods []string
		for method := range item {
			switch method {
			case "get", "post", "delete", "put", "patch":
				methods = append(methods, method)
			}
		}
		slices.Sort(methods)
		record := entry{Path: path, Methods: methods}
		if post, ok := item["post"].(map[string]any); ok {
			fields, err := schemaProperties(spec, post)
			if err != nil {
				return "", fmt.Errorf("%s: %w", path, err)
			}
			slices.Sort(fields)
			record.Fields = fields
		}
		doc = append(doc, record)
	}
	slices.SortFunc(doc, func(a, b entry) int { return strings.Compare(a.Path, b.Path) })
	encoded, err := json.Marshal(doc)
	return string(encoded), err
}
