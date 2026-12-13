package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crertel/meshy-cli/internal/api"
)

func TestV2ResourceListsAndCreativeLab(t *testing.T) {
	for _, test := range []struct {
		name, path, kind string
		legacy           bool
	}{
		{"rigging", "/openapi/v2/tasks", "rig", false},
		{"rigging-check", "/openapi/v2/tasks", "rig-check", false},
		{"animation", "/openapi/v2/tasks", "animate", false},
		{"text-to-3d", "/openapi/v2/tasks", "text-to-3d", false},
		{"cl-keychain-prototype", "/openapi/creative-lab/keychain/v1/prototype", "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			res, _ := api.ResourceByName(test.name)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != test.path || r.URL.Query().Get("type") != test.kind || r.URL.Query().Get("page_num") != "2" {
					t.Errorf("request: %s", r.URL)
				}
				if test.legacy {
					fmt.Fprint(w, `[{"id":"old","status":"SUCCEEDED"}]`)
					return
				}
				fmt.Fprint(w, `{"data":[{"id":"new","status":"SUCCEEDED","output":null}],"has_more":true}`)
			}))
			defer srv.Close()
			client := api.NewClient(srv.URL, "k", srv.Client())
			page, err := client.ListResource(context.Background(), res, 2, 10, "-created_at")
			if err != nil || len(page.Data) != 1 || page.HasMore == test.legacy {
				t.Fatalf("page=%+v err=%v", page, err)
			}
			wantTask := "/openapi/v2/tasks/id"
			if test.legacy {
				wantTask = test.path + "/id"
			}
			if res.TaskPath("id") != wantTask || res.StreamPath("id") != wantTask+"/stream" {
				t.Fatalf("task paths: %+v", res)
			}
		})
	}
}

func TestWaitHonorsRetryAfterAndDeadline(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "60")
		fmt.Fprint(w, `{"id":"pending","status":"PENDING","output":null}`)
	}))
	defer srv.Close()
	client := api.NewClient(srv.URL, "k", srv.Client())
	_, err := client.Wait(context.Background(), "/openapi/v2/tasks/pending", api.WaitOptions{Interval: time.Millisecond, Timeout: 80 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 1 {
		t.Fatalf("calls=%d error=%v", calls.Load(), err)
	}
}

func TestV2StructuredErrors(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprint(stream), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := `{"type":"invalid_input","code":"parameter_invalid_value","message":"bad input","doc_url":null,"status_code":400}`
				if stream {
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprintf(w, "event: error\ndata: %s\n\n", body)
				} else {
					w.Header().Set("Retry-After", "3")
					w.WriteHeader(400)
					fmt.Fprint(w, body)
				}
			}))
			defer srv.Close()
			c := api.NewClient(srv.URL, "k", srv.Client())
			var err error
			if stream {
				_, err = c.WaitStream(context.Background(), "/stream", api.WaitOptions{})
			} else {
				_, err = c.Get(context.Background(), "/task")
			}
			var apiErr *api.APIError
			if !errors.As(err, &apiErr) || apiErr.Code != "parameter_invalid_value" || apiErr.StatusCode != 400 {
				t.Fatalf("error=%#v", err)
			}
			if !stream && apiErr.RetryAfter != 3*time.Second {
				t.Fatalf("retry-after=%v", apiErr.RetryAfter)
			}
		})
	}
}

func TestV2AssetsPreserveImagesRigsAndLowPoly(t *testing.T) {
	var task api.Task
	err := json.Unmarshal([]byte(`{
 "id":"task", "input":{"image_url":"https://example.com/input.png"},
 "output":{
 "model_urls":{"glb":"https://example.com/main.glb"},
 "low_poly":{"id":"low","status":"SUCCEEDED","model_urls":{"glb":"https://example.com/low.glb"}},
 "image_urls":["https://example.com/image.png"],
 "basic_animations":{"walking_glb_url":"https://example.com/walk.glb"},
 "texture_urls":[{"base_color":"https://example.com/a.png"},{"base_color":"https://example.com/b.png"}]
 }}`), &task)
	if err != nil {
		t.Fatal(err)
	}
	assets := task.Assets()
	if len(assets) != 6 {
		t.Fatalf("assets=%+v", assets)
	}
	names := map[string]bool{}
	for _, asset := range assets {
		if names[asset.Name] {
			t.Fatalf("duplicate name: %s", asset.Name)
		}
		names[asset.Name] = true
	}
	for _, name := range []string{"glb", "low_poly_glb", "image_0", "walking_glb"} {
		if !names[name] {
			t.Errorf("missing %s: %+v", name, assets)
		}
	}
	low := task["output"].(map[string]any)["low_poly"].(map[string]any)
	low["status"] = "FAILED"
	low["task_error"] = map[string]any{"doc_url": "https://docs.meshy.ai/error"}
	if got := task.Assets(); len(got) != 5 {
		t.Fatalf("failed low-poly assets: %+v", got)
	}
}
