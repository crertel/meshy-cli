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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crertel/meshy-cli/internal/api"
	"github.com/crertel/meshy-cli/internal/cli"
	"github.com/crertel/meshy-cli/internal/store"
)

func TestCLICreateWaitJSONAndTracking(t *testing.T) {
	var gets atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /openapi/v2/image-to-3d", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"result": "cli-task-1"})
	})
	mux.HandleFunc("GET /openapi/v2/tasks/cli-task-1", func(w http.ResponseWriter, r *http.Request) {
		n := gets.Add(1)
		status := "IN_PROGRESS"
		if n >= 2 {
			status = "SUCCEEDED"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":       "cli-task-1",
			"status":   status,
			"progress": float64(n * 50),
			"model_urls": map[string]string{
				"glb": "https://cdn.example/model.glb",
			},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	dbPath := filepath.Join(t.TempDir(), "cli.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if _, err := st.CreateSession("sess-1", "batch"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	app := &cli.App{
		Store: st,
		Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard},
	}
	if err := cli.ExecuteWithApp(app, []string{
		"--api-key", "test-key",
		"--base-url", srv.URL,
		"--db", dbPath,
		"--json",
		"--session", "sess-1",
		"--tag", "batch-tag",
		"--poll-interval", "1ms",
		"image-to-3d", "create",
		"--image-url", "https://example.com/a.png",
	}); err != nil {
		t.Fatal(err)
	}

	createJSON := out.String()
	var created map[string]any
	if err := json.Unmarshal([]byte(createJSON), &created); err != nil {
		t.Fatalf("json create: %v out=%q", err, createJSON)
	}
	if created["result"] != "cli-task-1" && created["id"] != "cli-task-1" {
		t.Fatalf("create out = %s", createJSON)
	}

	tasks, err := st.ListTasks(store.TaskFilter{SessionID: "sess-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID != "cli-task-1" {
		t.Fatalf("tracked = %#v", tasks)
	}
	foundTag := false
	for _, tag := range tasks[0].Tags {
		if tag == "batch-tag" {
			foundTag = true
		}
	}
	if !foundTag {
		t.Fatalf("tags = %#v", tasks[0].Tags)
	}

	out.Reset()
	app2 := &cli.App{
		Store: st,
		Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard},
	}
	if err := cli.ExecuteWithApp(app2, []string{
		"--api-key", "test-key",
		"--base-url", srv.URL,
		"--db", dbPath,
		"--json",
		"--poll-interval", "1ms",
		"image-to-3d", "wait", "cli-task-1",
	}); err != nil {
		t.Fatal(err)
	}
	var waited api.Task
	if err := json.Unmarshal(out.Bytes(), &waited); err != nil {
		t.Fatalf("wait json: %v out=%q", err, out.String())
	}
	if waited.Status() != "SUCCEEDED" {
		t.Fatalf("wait status = %s out=%s", waited.Status(), out.String())
	}
	if waited.ID() != "cli-task-1" {
		t.Fatalf("wait id = %s", waited.ID())
	}
	if path := os.Getenv("EVIDENCE_JSON"); path != "" {
		// Durable proof: real create/wait JSON stdout from shipped CLI path.
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(f, "=== create JSON ===")
		fmt.Fprint(f, createJSON)
		fmt.Fprintln(f, "=== wait JSON ===")
		fmt.Fprint(f, out.String())
		_ = f.Close()
	}
	if lp := os.Getenv("EVIDENCE_LOCAL_STORE"); lp != "" {
		lf, err := os.OpenFile(lp, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(lf, "=== tracked tasks (from TestCLICreateWaitJSONAndTracking) ===")
		tasks, err := st.ListTasks(store.TaskFilter{SessionID: "sess-1"})
		if err != nil {
			t.Fatal(err)
		}
		enc := json.NewEncoder(lf)
		enc.SetIndent("", "  ")
		_ = enc.Encode(tasks)
		_ = lf.Close()
	}
	_ = time.Millisecond
}

func TestCLIConfigRoundTrip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "cfg.db")
	var out bytes.Buffer
	app := &cli.App{Print: &cli.Printer{Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{
		"--db", dbPath,
		"config", "set", "api_key", "msy_persist",
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "set api_key") {
		t.Fatalf("set out = %q", out.String())
	}

	out.Reset()
	app2 := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app2, []string{
		"--db", dbPath,
		"--json",
		"config", "list",
	}); err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["api_key"] == "msy_persist" {
		t.Fatal("api_key should be redacted in list")
	}
	if m["api_key"] == "" {
		t.Fatal("expected redacted api_key")
	}

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = os.Unsetenv("MESHY_API_KEY")
	cfg, src, err := cli.ResolveConfig("", "", dbPath, st)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "msy_persist" || src.APIKey != "sqlite" {
		t.Fatalf("cfg=%q src=%q", cfg.APIKey, src.APIKey)
	}
}

func TestCLISessionCommands(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sess.db")
	var out bytes.Buffer
	app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{
		"--db", dbPath,
		"--json",
		"session", "open", "my-work",
	}); err != nil {
		t.Fatal(err)
	}
	var sess store.Session
	if err := json.Unmarshal(out.Bytes(), &sess); err != nil {
		t.Fatalf("session json: %v out=%q", err, out.String())
	}
	if sess.Name != "my-work" || sess.ID == "" {
		t.Fatalf("sess = %#v", sess)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertTask(store.TrackedTask{
		ID:        "t1",
		Resource:  "text-to-3d",
		SessionID: sess.ID,
		Status:    "PENDING",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddTags("t1", []string{"x"}); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	out.Reset()
	app2 := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app2, []string{
		"--db", dbPath,
		"--json",
		"session", "show", sess.ID,
	}); err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	tasks, ok := payload["tasks"].([]any)
	if !ok || len(tasks) != 1 {
		t.Fatalf("show = %s", out.String())
	}
}

func TestHelpListsResources(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "h.db")
	var buf bytes.Buffer
	root := cli.NewRoot()
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{"--db", dbPath, "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	help := buf.String()
	for _, want := range []string{"text-to-3d", "image-to-3d", "text-to-motion", "remesh", "print", "creative-lab", "balance", "usage", "session", "config"} {
		if !strings.Contains(help, want) {
			t.Errorf("help missing %q", want)
		}
	}

	buf.Reset()
	root = cli.NewRoot()
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{"--db", dbPath, "image-to-3d", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	sub := buf.String()
	for _, want := range []string{"create", "get", "list", "delete", "wait", "download", "assets"} {
		if !strings.Contains(sub, want) {
			t.Errorf("image-to-3d help missing %q\n%s", want, sub)
		}
	}

	buf.Reset()
	root = cli.NewRoot()
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{"--db", dbPath, "rigging", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "list") {
		t.Fatalf("rigging help should include list:\n%s", buf.String())
	}

	buf.Reset()
	root = cli.NewRoot()
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{"--db", dbPath, "creative-lab", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	cl := buf.String()
	for _, want := range []string{"brick-figure", "keycap", "fidget-pixel", "fidget-collapsible"} {
		if !strings.Contains(cl, want) {
			t.Errorf("creative-lab help missing %q\n%s", want, cl)
		}
	}
}

func TestAssetsAndDownload(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	assetURL := srv.URL + "/files/image.png"
	mux.HandleFunc("GET /openapi/v2/tasks/img-1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":         "img-1",
			"status":     "SUCCEEDED",
			"image_urls": []any{assetURL},
		})
	})
	mux.HandleFunc("GET /files/image.png", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("PNGDATA"))
	})

	dbPath := filepath.Join(t.TempDir(), "a.db")
	outDir := filepath.Join(t.TempDir(), "dl")

	var out bytes.Buffer
	app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{
		"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json",
		"text-to-image", "assets", "img-1",
	}); err != nil {
		t.Fatal(err)
	}
	var listed map[string]any
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		t.Fatalf("assets json: %v %s", err, out.String())
	}
	assets, ok := listed["assets"].([]any)
	if !ok || len(assets) < 1 {
		t.Fatalf("assets payload: %s", out.String())
	}

	out.Reset()
	app2 := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app2, []string{
		"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json",
		"text-to-image", "download", "img-1", "--all", "-o", outDir,
	}); err != nil {
		t.Fatal(err)
	}
	var dl map[string]any
	if err := json.Unmarshal(out.Bytes(), &dl); err != nil {
		t.Fatal(err)
	}
	files, ok := dl["files"].(map[string]any)
	if !ok || len(files) < 1 {
		t.Fatalf("download: %s", out.String())
	}
	for _, p := range files {
		path, _ := p.(string)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != "PNGDATA" {
			t.Fatalf("file content %q", b)
		}
	}
}

func TestCreateSyncDownload(t *testing.T) {
	var gets atomic.Int32
	mux := http.NewServeMux()
	var srvURL string
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL

	mux.HandleFunc("POST /openapi/v2/image-to-3d", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"result": "sync-1"})
	})
	mux.HandleFunc("GET /openapi/v2/tasks/sync-1", func(w http.ResponseWriter, r *http.Request) {
		n := gets.Add(1)
		status := "IN_PROGRESS"
		if n >= 2 {
			status = "SUCCEEDED"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     "sync-1",
			"status": status,
			"model_urls": map[string]any{
				"glb": srvURL + "/m.glb",
			},
		})
	})
	mux.HandleFunc("GET /m.glb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("GLB"))
	})

	dbPath := filepath.Join(t.TempDir(), "s.db")
	outDir := filepath.Join(t.TempDir(), "out")
	var out bytes.Buffer
	app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{
		"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json",
		"--poll-interval", "1ms",
		"image-to-3d", "create",
		"--image-url", "https://x/a.png",
		"--sync", "--download", "-o", outDir,
	}); err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("%v %s", err, out.String())
	}
	files, ok := payload["files"].(map[string]any)
	if !ok || len(files) < 1 {
		t.Fatalf("expected files in %s", out.String())
	}
	_ = srvURL
}

func TestImageModelsCatalog(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "m.db")
	var out bytes.Buffer
	app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{
		"--db", dbPath, "--json",
		"text-to-image", "models",
	}); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) < 3 {
		t.Fatalf("models = %s", out.String())
	}
}

func TestEZProfilesAndHelp(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "p.db")
	var out bytes.Buffer
	app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{"--db", dbPath, "--json", "ez", "profiles"}); err != nil {
		t.Fatal(err)
	}
	var profiles []map[string]any
	if err := json.Unmarshal(out.Bytes(), &profiles); err != nil {
		t.Fatalf("%v %s", err, out.String())
	}
	if len(profiles) < 4 {
		t.Fatalf("profiles = %s", out.String())
	}

	var buf bytes.Buffer
	root := cli.NewRoot()
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{"--db", dbPath, "ez", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	h := buf.String()
	for _, want := range []string{"textured-3d", "image-to-3d", "retexture", "remesh", "image-to-image", "multi-image-to-3d", "print-analyze", "print-repair", "profiles"} {
		if !strings.Contains(h, want) {
			t.Errorf("ez help missing %q", want)
		}
	}
}

func TestEZTextured3DWorkflow(t *testing.T) {
	var creates, gets atomic.Int32
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("POST /openapi/v2/text-to-3d", func(w http.ResponseWriter, r *http.Request) {
		creates.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, exists := body["mode"]; exists {
			t.Errorf("one-call request contains mode: %#v", body)
		}
		if body["texture_model"] != "meshy-7" || body["should_texture"] != true {
			t.Errorf("texture settings: %#v", body)
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "model-1", "status": "PENDING", "output": nil})
	})
	mux.HandleFunc("GET /openapi/v2/tasks/model-1", func(w http.ResponseWriter, r *http.Request) {
		status := "IN_PROGRESS"
		var output any
		if gets.Add(1) >= 2 {
			status = "SUCCEEDED"
			output = map[string]any{
				"model_urls":   map[string]any{"glb": srv.URL + "/m.glb", "fbx": srv.URL + "/m.fbx"},
				"texture_urls": []any{map[string]any{"base_color": srv.URL + "/bc.png"}},
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "model-1", "status": status, "output": output})
	})
	mux.HandleFunc("GET /m.glb", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("GLB")) })
	mux.HandleFunc("GET /m.fbx", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("FBX")) })
	mux.HandleFunc("GET /bc.png", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("PNG")) })

	dbPath := filepath.Join(t.TempDir(), "ez.db")
	outDir := filepath.Join(t.TempDir(), "out")
	var out bytes.Buffer
	app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{
		"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json",
		"--poll-interval", "1ms", "--quiet",
		"ez", "textured-3d",
		"--prompt", "beefcake minotaur",
		"--name", "minotaur",
		"--profile", "game-hero",
		"-o", outDir,
	}); err != nil {
		t.Fatal(err)
	}
	var man map[string]any
	if err := json.Unmarshal(out.Bytes(), &man); err != nil {
		t.Fatalf("%v %s", err, out.String())
	}
	if man["task_id"] != "model-1" || creates.Load() != 1 {
		t.Fatalf("ids: %s", out.String())
	}
	files, _ := man["files"].(map[string]any)
	if _, ok := files["glb"]; !ok {
		t.Fatalf("expected glb file: %s", out.String())
	}
	// game-hero is glb only by default
	if _, ok := files["fbx"]; ok {
		t.Fatalf("game-hero should not download fbx by default: %s", out.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "manifest.json")); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadMultiFormatAndTextures(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("GET /openapi/v2/tasks/t1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":     "t1",
			"status": "SUCCEEDED",
			"model_urls": map[string]any{
				"glb": srv.URL + "/a.glb",
				"fbx": srv.URL + "/a.fbx",
			},
			"texture_urls": []any{
				map[string]any{"base_color": srv.URL + "/bc.png", "normal": srv.URL + "/n.png"},
			},
		})
	})
	mux.HandleFunc("GET /a.glb", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("G")) })
	mux.HandleFunc("GET /a.fbx", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("F")) })
	mux.HandleFunc("GET /bc.png", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("B")) })
	mux.HandleFunc("GET /n.png", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("N")) })

	dbPath := filepath.Join(t.TempDir(), "d.db")
	outDir := filepath.Join(t.TempDir(), "dl")
	var out bytes.Buffer
	app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{
		"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json",
		"image-to-3d", "download", "t1",
		"--format", "glb,fbx", "--textures",
		"--name", "hero", "-o", outDir,
	}); err != nil {
		t.Fatal(err)
	}
	var dl map[string]any
	if err := json.Unmarshal(out.Bytes(), &dl); err != nil {
		t.Fatal(err)
	}
	files, _ := dl["files"].(map[string]any)
	for _, want := range []string{"glb", "fbx", "base_color", "normal"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("missing %s in %v", want, files)
		}
	}
}

func TestMissingAuthClearError(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "noauth.db")
	_ = os.Unsetenv("MESHY_API_KEY")
	app := &cli.App{Print: &cli.Printer{Out: io.Discard, Err: io.Discard}}
	err := cli.ExecuteWithApp(app, []string{
		"--db", dbPath,
		"balance", "get",
	})
	if err == nil {
		t.Fatal("expected missing API key error")
	}
	if !strings.Contains(err.Error(), "API key") {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateFlagsCoverage(t *testing.T) {
	var gotBodies []map[string]any
	mux := http.NewServeMux()
	capture := func(path string) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode body: %v", err)
			}
			gotBodies = append(gotBodies, body)
			_ = json.NewEncoder(w).Encode(map[string]string{"result": "task-x"})
		})
	}
	capture("/openapi/v2/retexture")
	capture("/openapi/v2/animations")
	capture("/openapi/v2/print/multi-color")
	capture("/openapi/v2/image-to-3d")
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	dbPath := filepath.Join(t.TempDir(), "flags.db")
	run := func(args ...string) {
		var out bytes.Buffer
		app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
		full := append([]string{"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json"}, args...)
		if err := cli.ExecuteWithApp(app, full); err != nil {
			t.Fatalf("args %v: %v", args, err)
		}
	}

	run("retexture", "create",
		"--input-task-id", "src-1",
		"--text-style-prompt", "gold armor",
		"--enable-original-uv",
		"--enable-pbr",
		"--texture-resolution", "4k",
		"--target-formats", "glb,fbx",
	)
	run("animation", "create",
		"--rig-task-id", "rig-1",
		"--action-id", "92",
		"--post-process-operation", "change_fps",
		"--post-process-fps", "24",
	)
	run("print", "multi-color", "create",
		"--input-task-id", "src-2",
		"--max-colors", "8",
	)
	run("image-to-3d", "create",
		"--image-url", "https://example.com/a.png",
		"--should-texture",
		"--should-remesh",
		"--enable-pbr",
		"--pose-mode", "a-pose",
		"--decimation-mode", "2",
		"--multi-view-thumbnails",
		"--auto-size",
		"--origin-at", "center",
		"--target-formats", "glb",
	)

	if len(gotBodies) != 4 {
		t.Fatalf("expected 4 creates, got %d", len(gotBodies))
	}

	// retexture
	r := gotBodies[0]
	if r["texture_prompt"] != "gold armor" {
		t.Fatalf("retexture text_style_prompt: %#v", r)
	}
	if r["uv_mode"] != "preserve" {
		t.Fatalf("enable_original_uv: %#v", r)
	}
	formats, _ := r["target_formats"].([]any)
	if len(formats) != 2 {
		t.Fatalf("target_formats: %#v", r["target_formats"])
	}

	// animation post_process
	a := gotBodies[1]
	pp, _ := a["post_process"].(map[string]any)
	if pp == nil || pp["operation_type"] != "change_fps" {
		t.Fatalf("post_process: %#v", a)
	}
	if int(pp["fps"].(float64)) != 24 {
		t.Fatalf("fps: %#v", pp)
	}
	if int(a["action_id"].(float64)) != 92 {
		t.Fatalf("action_id: %#v", a)
	}

	// multi-color
	p := gotBodies[2]
	if int(p["max_colors"].(float64)) != 8 {
		t.Fatalf("max_colors: %#v", p)
	}

	// image-to-3d
	i := gotBodies[3]
	for _, key := range []string{"should_texture", "should_remesh", "enable_pbr", "multi_view_thumbnails", "auto_size"} {
		if i[key] != true {
			t.Fatalf("%s not true in %#v", key, i)
		}
	}
	if i["pose_mode"] != "a-pose" || i["origin_at"] != "center" {
		t.Fatalf("pose/origin: %#v", i)
	}
	if int(i["decimation_mode"].(float64)) != 2 {
		t.Fatalf("decimation_mode: %#v", i)
	}
}

func TestUpdatedAPIFlags(t *testing.T) {
	var bodies []map[string]any
	var meta string
	mux := http.NewServeMux()
	capture := func(path string) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			if h := r.Header.Get("X-Meshy-Metadata"); h != "" {
				meta = h
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode: %v", err)
			}
			bodies = append(bodies, body)
			_ = json.NewEncoder(w).Encode(map[string]string{"result": "task-x"})
		})
	}
	capture("/openapi/v2/print/split")
	capture("/openapi/v2/text-to-motion")
	capture("/openapi/v2/animations")
	capture("/openapi/creative-lab/fidget-pixel/v1/build")
	capture("/openapi/creative-lab/keychain/v1/prototype")
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	dbPath := filepath.Join(t.TempDir(), "drift.db")
	run := func(args ...string) {
		app := &cli.App{Print: &cli.Printer{JSON: true, Out: io.Discard, Err: io.Discard}}
		full := append([]string{"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json",
			"--metadata", "user=alex@example.com", "--metadata", "team=fab"}, args...)
		if err := cli.ExecuteWithApp(app, full); err != nil {
			t.Fatalf("args %v: %v", args, err)
		}
	}
	run("print", "split", "create",
		"--input-task-id", "src",
		"--mode", "by_parts",
		"--prompt", "head, torso",
		"--connectors",
		"--connector-type", "cylinder",
		"--connector-size", "0.4",
		"--layout", "on_plate",
	)
	run("text-to-motion", "create",
		"--prompt", "a character waving",
		"--duration", "3",
		"--mode", "swift",
	)
	run("animation", "create",
		"--rig-task-id", "rig-1",
		"--action-ids", "10,25",
		"--motion-task-id", "motion-1",
	)
	run("creative-lab", "fidget-pixel", "build", "create",
		"--input-task-id", "proto-1",
		"--shape", "hex",
		"--grid-size", "16",
		"--output-format", "3mf",
		"--task-name", "board",
	)
	run("creative-lab", "keychain", "prototype", "create",
		"--image-url", "https://example.com/a.png",
	)

	if len(bodies) != 5 {
		t.Fatalf("creates: %d", len(bodies))
	}
	split := bodies[0]
	if split["mode"] != "by_parts" || split["connectors"] != true || split["layout"] != "on_plate" {
		t.Fatalf("split: %#v", split)
	}
	if split["connector_size"].(float64) != 0.4 {
		t.Fatalf("connector_size: %#v", split["connector_size"])
	}
	motion := bodies[1]
	if motion["mode"] != "swift" || motion["prompt"] != "a character waving" || motion["duration"].(float64) != 3 {
		t.Fatalf("motion: %#v", motion)
	}
	anim := bodies[2]
	ids, _ := anim["action_ids"].([]any)
	if len(ids) != 2 || anim["motion_task_id"] != "motion-1" {
		t.Fatalf("animation: %#v", anim)
	}
	pixel := bodies[3]
	opts, _ := pixel["options"].(map[string]any)
	out, _ := pixel["output"].(map[string]any)
	if opts["shape"] != "hex" || int(opts["grid_size"].(float64)) != 16 || out["format"] != "3mf" || pixel["name"] != "board" {
		t.Fatalf("pixel: %#v", pixel)
	}
	if _, ok := pixel["shape"]; ok {
		t.Fatalf("shape should be nested, got %#v", pixel)
	}
	if meta != "user=alex@example.com,team=fab" {
		t.Fatalf("metadata header %q", meta)
	}
}

func TestCreativeLabReliefAndLampOptions(t *testing.T) {
	var bodies []map[string]any
	mux := http.NewServeMux()
	capture := func(path string) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode: %v", err)
			}
			bodies = append(bodies, body)
			_ = json.NewEncoder(w).Encode(map[string]string{"result": "task-x"})
		})
	}
	capture("/openapi/creative-lab/keychain/v1/prototype")
	capture("/openapi/creative-lab/keychain/v1/build")
	capture("/openapi/creative-lab/fridge-magnet/v1/build")
	capture("/openapi/creative-lab/lamp/v1/build")
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	dbPath := filepath.Join(t.TempDir(), "lab.db")
	run := func(args ...string) {
		t.Helper()
		app := &cli.App{Print: &cli.Printer{JSON: true, Out: io.Discard, Err: io.Discard}}
		full := append([]string{"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json"}, args...)
		if err := cli.ExecuteWithApp(app, full); err != nil {
			t.Fatalf("args %v: %v", args, err)
		}
	}
	run("creative-lab", "keychain", "prototype", "create",
		"--image-url", "https://example.com/pet.png",
		"--name-text", "Luna",
	)
	run("creative-lab", "keychain", "build", "create",
		"--input-task-id", "proto-1",
		"--badge-shape", "star",
		"--size-mm", "40",
		"--relief-height-mm", "2.5",
		"--output-format", "glb",
	)
	run("creative-lab", "fridge-magnet", "build", "create",
		"--input-task-id", "proto-2",
		"--badge-shape", "rounded-rect",
		"--size-mm", "60",
	)
	run("creative-lab", "lamp", "build", "create",
		"--input-task-id", "proto-3",
		"--diameter-mm", "120",
		"--thickness-mm", "2",
		"--cut-amount-percent", "30",
		"--light-source-preset", "bambu_mh001_60mm",
		"--output-format", "stl",
	)
	if len(bodies) != 4 {
		t.Fatalf("creates: %d", len(bodies))
	}
	proto := bodies[0]
	if proto["name_text"] != "Luna" || proto["image_url"] != "https://example.com/pet.png" {
		t.Fatalf("prototype: %#v", proto)
	}
	if _, ok := proto["options"]; ok {
		t.Fatalf("prototype options: %#v", proto)
	}
	keychain := bodies[1]
	opts, _ := keychain["options"].(map[string]any)
	out, _ := keychain["output"].(map[string]any)
	if opts["badge_shape"] != "star" || opts["size_mm"].(float64) != 40 || opts["relief_height_mm"].(float64) != 2.5 || out["format"] != "glb" {
		t.Fatalf("keychain build: %#v", keychain)
	}
	if _, ok := keychain["badge_shape"]; ok || keychain["name_text"] != nil {
		t.Fatalf("keychain build leaked fields: %#v", keychain)
	}
	magnet := bodies[2]
	mopts, _ := magnet["options"].(map[string]any)
	if mopts["badge_shape"] != "rounded-rect" || mopts["size_mm"].(float64) != 60 {
		t.Fatalf("magnet: %#v", magnet)
	}
	if _, ok := mopts["relief_height_mm"]; ok {
		t.Fatalf("unset relief height was sent: %#v", magnet)
	}
	lamp := bodies[3]
	lopts, _ := lamp["options"].(map[string]any)
	lout, _ := lamp["output"].(map[string]any)
	if lopts["diameter_mm"].(float64) != 120 || lopts["thickness_mm"].(float64) != 2 || lopts["cut_amount_percent"].(float64) != 30 || lopts["light_source_preset"] != "bambu_mh001_60mm" || lout["format"] != "stl" {
		t.Fatalf("lamp: %#v", lamp)
	}
}

func TestAnimationLibraryAndUsageCLI(t *testing.T) {
	var got []string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /openapi/v2/animations/library", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.RequestURI())
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("auth %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`[{"action_id":92,"name":"Double Combo Attack"}]`))
	})
	mux.HandleFunc("GET /openapi/v2/usage/tasks", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.RequestURI())
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{}, "has_more": false})
	})
	mux.HandleFunc("GET /openapi/v2/tasks", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.RequestURI())
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{}, "has_more": false})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	dbPath := filepath.Join(t.TempDir(), "lib.db")
	run := func(args ...string) {
		var out bytes.Buffer
		app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
		full := append([]string{"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json"}, args...)
		if err := cli.ExecuteWithApp(app, full); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	run("animation", "library", "--category", "Fighting", "--search", "combo")
	run("usage", "list", "--start", "2026-08-01T00:00:00Z", "--endpoint", "image-to-3d", "--status", "SUCCEEDED")
	run("rigging", "list", "--sort", "-created_at", "--page", "2")
	joined := strings.Join(got, " ")
	for _, want := range []string{"/openapi/v2/animations/library", "category=Fighting", "search=combo", "/openapi/v2/usage/tasks", "endpoints=image-to-3d", "/openapi/v2/tasks", "type=rig", "sort_by=-created_at"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
}

func TestListAllWalksPages(t *testing.T) {
	var taskPages, usagePages []string
	mux := http.NewServeMux()
	page := func(id string, more bool) string {
		return fmt.Sprintf(`{"data":[{"id":%q,"status":"SUCCEEDED"}],"has_more":%t}`, id, more)
	}
	mux.HandleFunc("GET /openapi/v2/tasks", func(w http.ResponseWriter, r *http.Request) {
		taskPages = append(taskPages, r.URL.Query().Get("page_num"))
		if r.URL.Query().Get("page_num") == "1" {
			fmt.Fprint(w, page("a", true))
			return
		}
		fmt.Fprint(w, page("b", false))
	})
	mux.HandleFunc("GET /openapi/v2/usage/tasks", func(w http.ResponseWriter, r *http.Request) {
		usagePages = append(usagePages, r.URL.Query().Get("page_num"))
		if r.URL.Query().Get("page_num") == "1" {
			fmt.Fprint(w, page("u1", true))
			return
		}
		fmt.Fprint(w, page("u2", false))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	dbPath := filepath.Join(t.TempDir(), "pages.db")
	run := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		app := &cli.App{Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
		full := append([]string{"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "--json"}, args...)
		if err := cli.ExecuteWithApp(app, full); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}
	body := run("text-to-3d", "list", "--all")
	if !strings.Contains(body, `"a"`) || !strings.Contains(body, `"b"`) || strings.Contains(body, `"has_more": true`) {
		t.Fatalf("list --all: %s", body)
	}
	if len(taskPages) != 2 || taskPages[0] != "1" || taskPages[1] != "2" {
		t.Fatalf("task pages: %v", taskPages)
	}
	usage := run("usage", "list", "--all")
	if !strings.Contains(usage, `"u1"`) || !strings.Contains(usage, `"u2"`) {
		t.Fatalf("usage --all: %s", usage)
	}
	if len(usagePages) != 2 || usagePages[0] != "1" || usagePages[1] != "2" {
		t.Fatalf("usage pages: %v", usagePages)
	}

	taskPages = nil
	var human bytes.Buffer
	app := &cli.App{Print: &cli.Printer{Out: &human, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{"--api-key", "k", "--base-url", srv.URL, "--db", dbPath, "text-to-3d", "list"}); err != nil {
		t.Fatal(err)
	}
	if len(taskPages) != 1 || !strings.Contains(human.String(), "More tasks available") {
		t.Fatalf("pages=%v out=%s", taskPages, human.String())
	}
}
