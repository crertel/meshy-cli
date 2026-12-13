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
	keychain := app.createPlainCmd(mustResource(t, "cl-keychain-build"))
	for _, name := range []string{"badge-shape", "size-mm", "relief-height-mm", "output-format", "input-task-id"} {
		if keychain.Flags().Lookup(name) == nil {
			t.Errorf("keychain build missing --%s", name)
		}
	}
	for _, absent := range []string{"name-text", "diameter-mm", "remove-background", "shape"} {
		if keychain.Flags().Lookup(absent) != nil {
			t.Errorf("keychain build advertises --%s", absent)
		}
	}
	magnet := app.createPlainCmd(mustResource(t, "cl-fridge-magnet-build"))
	if magnet.Flags().Lookup("badge-shape") == nil || magnet.Flags().Lookup("diameter-mm") != nil {
		t.Fatalf("fridge-magnet build flags = %s", flagNames(magnet.Flags()))
	}
	lamp := app.createPlainCmd(mustResource(t, "cl-lamp-build"))
	for _, name := range []string{"diameter-mm", "thickness-mm", "cut-amount-percent", "light-source-preset", "output-format"} {
		if lamp.Flags().Lookup(name) == nil {
			t.Errorf("lamp build missing --%s", name)
		}
	}
	if lamp.Flags().Lookup("badge-shape") != nil || lamp.Flags().Lookup("name-text") != nil {
		t.Fatalf("lamp build flags = %s", flagNames(lamp.Flags()))
	}
	keyProto := app.createPlainCmd(mustResource(t, "cl-keychain-prototype"))
	if keyProto.Flags().Lookup("name-text") == nil || keyProto.Flags().Lookup("badge-shape") != nil {
		t.Fatalf("keychain prototype flags = %s", flagNames(keyProto.Flags()))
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
		drift, err := openAPIDrift(want, got)
		if err != nil {
			t.Fatal(err)
		}
		t.Fatalf("pinned OpenAPI drifted from %s\n%s\nupdate internal/api/testdata/openapi-v2.json from that document and adjust request fields", openAPILiveURL, drift)
	}
}

func TestOpenAPIDriftNamesPathsAndFields(t *testing.T) {
	pinned := map[string]any{
		"paths": map[string]any{
			"/v2/tasks":   openAPIPost("get", "post", "mode", "prompt"),
			"/v2/retired": openAPIPost("post", "prompt"),
		},
	}
	live := map[string]any{
		"paths": map[string]any{
			"/v2/tasks": openAPIPost("post", "prompt", "seed"),
			"/v2/new":   openAPIPost("post", "image_url"),
		},
	}
	want, err := openAPIDigest(pinned)
	if err != nil {
		t.Fatal(err)
	}
	got, err := openAPIDigest(live)
	if err != nil {
		t.Fatal(err)
	}
	drift, err := openAPIDrift(want, got)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"added paths:\n  /v2/new",
		"removed paths:\n  /v2/retired",
		"/v2/tasks:\n  added fields: seed\n  removed fields: mode\n  methods: get post -> post",
	} {
		if !strings.Contains(drift, line) {
			t.Errorf("missing %q in\n%s", line, drift)
		}
	}
	same, err := openAPIDrift(want, want)
	if err != nil || same != "" {
		t.Fatalf("same drift %q err=%v", same, err)
	}
}

func openAPIPost(methodsAndFields ...string) map[string]any {
	item := map[string]any{}
	var fields []string
	for _, part := range methodsAndFields {
		switch part {
		case "get", "post", "delete", "put", "patch":
			item[part] = map[string]any{}
		default:
			fields = append(fields, part)
		}
	}
	if _, ok := item["post"]; ok {
		props := map[string]any{}
		for _, field := range fields {
			props[field] = map[string]any{}
		}
		item["post"] = map[string]any{
			"requestBody": map[string]any{
				"content": map[string]any{
					"application/json": map[string]any{
						"schema": map[string]any{"properties": props},
					},
				},
			},
		}
	}
	return item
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

type openAPIEntry struct {
	Path    string   `json:"path"`
	Methods []string `json:"methods"`
	Fields  []string `json:"fields,omitempty"`
}

func openAPIDigest(spec map[string]any) (string, error) {
	doc, err := openAPIDocument(spec)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(doc)
	return string(encoded), err
}

func openAPIDocument(spec map[string]any) ([]openAPIEntry, error) {
	paths, _ := spec["paths"].(map[string]any)
	doc := make([]openAPIEntry, 0, len(paths))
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
		record := openAPIEntry{Path: path, Methods: methods}
		if post, ok := item["post"].(map[string]any); ok {
			fields, err := schemaProperties(spec, post)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			slices.Sort(fields)
			record.Fields = fields
		}
		doc = append(doc, record)
	}
	slices.SortFunc(doc, func(a, b openAPIEntry) int { return strings.Compare(a.Path, b.Path) })
	return doc, nil
}

func openAPIDrift(pinned, live string) (string, error) {
	var want, got []openAPIEntry
	if err := json.Unmarshal([]byte(pinned), &want); err != nil {
		return "", err
	}
	if err := json.Unmarshal([]byte(live), &got); err != nil {
		return "", err
	}
	byPath := func(doc []openAPIEntry) map[string]openAPIEntry {
		out := make(map[string]openAPIEntry, len(doc))
		for _, entry := range doc {
			out[entry.Path] = entry
		}
		return out
	}
	pinnedPaths, livePaths := byPath(want), byPath(got)
	var addedPaths, removedPaths []string
	for path := range livePaths {
		if _, ok := pinnedPaths[path]; !ok {
			addedPaths = append(addedPaths, path)
		}
	}
	for path := range pinnedPaths {
		if _, ok := livePaths[path]; !ok {
			removedPaths = append(removedPaths, path)
		}
	}
	slices.Sort(addedPaths)
	slices.Sort(removedPaths)
	var b strings.Builder
	writeList := func(title string, items []string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&b, "%s\n", title)
		for _, item := range items {
			fmt.Fprintf(&b, "  %s\n", item)
		}
	}
	writeList("added paths:", addedPaths)
	writeList("removed paths:", removedPaths)
	var shared []string
	for path := range pinnedPaths {
		if _, ok := livePaths[path]; ok {
			shared = append(shared, path)
		}
	}
	slices.Sort(shared)
	for _, path := range shared {
		before, after := pinnedPaths[path], livePaths[path]
		addedFields, removedFields := stringDiff(before.Fields, after.Fields)
		methods := ""
		if !slices.Equal(before.Methods, after.Methods) {
			methods = strings.Join(before.Methods, " ") + " -> " + strings.Join(after.Methods, " ")
		}
		if len(addedFields) == 0 && len(removedFields) == 0 && methods == "" {
			continue
		}
		fmt.Fprintf(&b, "%s:\n", path)
		if len(addedFields) > 0 {
			fmt.Fprintf(&b, "  added fields: %s\n", strings.Join(addedFields, " "))
		}
		if len(removedFields) > 0 {
			fmt.Fprintf(&b, "  removed fields: %s\n", strings.Join(removedFields, " "))
		}
		if methods != "" {
			fmt.Fprintf(&b, "  methods: %s\n", methods)
		}
	}
	if b.Len() == 0 && pinned != live {
		return "digest changed", nil
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func stringDiff(before, after []string) (added, removed []string) {
	old := map[string]bool{}
	for _, item := range before {
		old[item] = true
	}
	next := map[string]bool{}
	for _, item := range after {
		next[item] = true
	}
	for _, item := range after {
		if !old[item] {
			added = append(added, item)
		}
	}
	for _, item := range before {
		if !next[item] {
			removed = append(removed, item)
		}
	}
	slices.Sort(added)
	slices.Sort(removed)
	return added, removed
}
