package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCreateAndWaitRetryTooManyRequests(t *testing.T) {
	var creates, polls atomic.Int32
	var slept []time.Duration
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			if creates.Add(1) == 1 {
				w.Header().Set("Retry-After", "30")
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprint(w, `{"code":"rate_limit_exceeded","message":"slow down"}`)
				return
			}
			fmt.Fprint(w, `{"id":"task-1"}`)
		default:
			if polls.Add(1) == 1 {
				w.Header().Set("Retry-After", "5")
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprint(w, `{"code":"rate_limit_exceeded","message":"slow down"}`)
				return
			}
			fmt.Fprint(w, `{"id":"task-1","status":"SUCCEEDED"}`)
		}
	}))
	defer srv.Close()
	client := NewClient(srv.URL, "k", srv.Client())
	client.retryWait = func(context.Context, time.Duration) error { return nil }
	client.OnRetry = func(delay time.Duration) { slept = append(slept, delay) }

	id, err := client.Create(context.Background(), "/openapi/v2/text-to-3d", map[string]any{"prompt": "crate"})
	if err != nil || id != "task-1" || creates.Load() != 2 {
		t.Fatalf("id=%s creates=%d err=%v", id, creates.Load(), err)
	}
	task, err := client.Wait(context.Background(), "/openapi/v2/tasks/task-1", WaitOptions{Interval: time.Millisecond})
	if err != nil || task.Status() != "SUCCEEDED" || polls.Load() != 2 {
		t.Fatalf("status=%s polls=%d err=%v", task.Status(), polls.Load(), err)
	}
	if len(slept) != 2 || slept[0] != 30*time.Second || slept[1] != 5*time.Second {
		t.Fatalf("slept=%v", slept)
	}
}

func TestCreateStopsWhenRetryIsCancelled(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"code":"pending_task_limit_reached","message":"queue full"}`)
	}))
	defer srv.Close()
	client := NewClient(srv.URL, "k", srv.Client())
	client.retryWait = func(context.Context, time.Duration) error { return context.Canceled }
	_, err := client.Create(context.Background(), "/openapi/v2/text-to-3d", map[string]any{"prompt": "crate"})
	if err != context.Canceled || calls.Load() != 1 {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client.retryWait = nil
	if err := client.sleepRetry(ctx, time.Minute); err != context.Canceled {
		t.Fatalf("sleep=%v", err)
	}
}

func TestWaitStreamRetriesTooManyRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"code":"rate_limit_exceeded","message":"slow down"}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"id\":\"s1\",\"status\":\"SUCCEEDED\"}\n\n")
	}))
	defer srv.Close()
	client := NewClient(srv.URL, "k", srv.Client())
	client.retryWait = func(context.Context, time.Duration) error { return nil }
	task, err := client.WaitStream(context.Background(), "/openapi/v2/tasks/s1/stream", WaitOptions{})
	if err != nil || task.Status() != "SUCCEEDED" || calls.Load() != 2 {
		t.Fatalf("status=%s calls=%d err=%v", task.Status(), calls.Load(), err)
	}
}

func TestListResourceAllWalksHasMore(t *testing.T) {
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages = append(pages, r.URL.Query().Get("page_num"))
		switch r.URL.Query().Get("page_num") {
		case "2":
			fmt.Fprint(w, `{"data":[{"id":"a"}],"has_more":true}`)
		case "3":
			fmt.Fprint(w, `{"data":[{"id":"b"}],"has_more":false}`)
		default:
			t.Errorf("page %s", r.URL.Query().Get("page_num"))
		}
	}))
	defer srv.Close()
	res, ok := ResourceByName("text-to-3d")
	if !ok {
		t.Fatal("missing text-to-3d")
	}
	client := NewClient(srv.URL, "k", srv.Client())
	page, err := client.ListResourceAll(context.Background(), res, 2, 10, "-created_at")
	if err != nil || page.HasMore || len(page.Data) != 2 || page.Data[0].ID() != "a" || page.Data[1].ID() != "b" {
		t.Fatalf("page=%+v pages=%v err=%v", page, pages, err)
	}
	if len(pages) != 2 || pages[0] != "2" || pages[1] != "3" {
		t.Fatalf("pages=%v", pages)
	}
}
