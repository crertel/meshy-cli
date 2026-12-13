// Package api implements a Meshy REST client for async generation tasks.
package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://api.meshy.ai"

// Client talks to the Meshy OpenAPI.
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	// Metadata is an X-Meshy-Metadata value (W3C baggage: k=v,k=v).
	// Create sends it on every task except Creative Lab, which ignores the header.
	Metadata string
	// OnRetry runs before a 429 retry sleeps. Nil stays quiet.
	OnRetry func(delay time.Duration)
	// retryWait replaces the 429 sleep in tests.
	retryWait func(context.Context, time.Duration) error
}

// NewClient returns a client with defaults applied.
func NewClient(baseURL, apiKey string, httpClient *http.Client) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 120 * time.Second}
	}
	return &Client{
		BaseURL:    baseURL,
		APIKey:     apiKey,
		HTTPClient: httpClient,
	}
}

// CreateResult is the POST create response body.
type CreateResult struct {
	ID     string `json:"id"`
	Result string `json:"result"`
}

// TaskError is nested under task_error on failed tasks.
type TaskError struct {
	Message string `json:"message"`
}

// Task is a generic Meshy task payload. Unknown fields are preserved via Raw.
type Task map[string]any

func (t Task) ID() string {
	if v, ok := t["id"].(string); ok {
		return v
	}
	return ""
}

func (t Task) Status() string {
	if v, ok := t["status"].(string); ok {
		return v
	}
	return ""
}

func (t Task) Progress() float64 {
	switch v := t["progress"].(type) {
	case float64:
		return v
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}

func (t Task) TaskErrorMessage() string {
	te, ok := t["task_error"].(map[string]any)
	if !ok {
		return ""
	}
	if m, ok := te["message"].(string); ok {
		return m
	}
	return ""
}

// Terminal returns true when status is SUCCEEDED, FAILED, or CANCELED.
func (t Task) Terminal() bool {
	switch t.Status() {
	case "SUCCEEDED", "FAILED", "CANCELED":
		return true
	}
	return false
}

// ModelURLs extracts model_urls if present.
func (t Task) ModelURLs() map[string]string {
	out := map[string]string{}
	source := t
	if output, ok := t["output"].(map[string]any); ok {
		source = Task(output)
	}
	mu, ok := source["model_urls"].(map[string]any)
	if !ok {
		return out
	}
	for k, v := range mu {
		if s, ok := v.(string); ok && s != "" {
			out[k] = s
		}
	}
	return out
}

// APIError is a non-2xx HTTP response from Meshy.
type APIError struct {
	StatusCode int
	Body       string
	Message    string
	Type       string
	Code       string
	DocURL     string
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("meshy api error %d: %s", e.StatusCode, e.Message)
	}
	if e.Body != "" {
		return fmt.Sprintf("meshy api error %d: %s", e.StatusCode, truncate(e.Body, 400))
	}
	return fmt.Sprintf("meshy api error %d", e.StatusCode)
}

func decodeAPIError(status int, data []byte, headers http.Header) *APIError {
	var fields map[string]any
	_ = json.Unmarshal(data, &fields)
	get := func(key string) string { value, _ := fields[key].(string); return value }
	return &APIError{StatusCode: status, Body: string(data), Message: get("message"),
		Type: get("type"), Code: get("code"), DocURL: get("doc_url"), RetryAfter: retryAfter(headers)}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// doJSON performs an authenticated JSON request.
func (c *Client) doJSON(ctx context.Context, method, path string, query url.Values, body any, out any, headers map[string]string) error {
	return c.doJSONHeaders(ctx, method, path, query, body, out, headers, nil)
}

func (c *Client) doJSONHeaders(ctx context.Context, method, path string, query url.Values, body any, out any, headers map[string]string, responseHeaders *http.Header) error {
	if c.APIKey == "" {
		return fmt.Errorf("missing API key: set --api-key, MESHY_API_KEY, or `meshy config set api_key <key>`")
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		rdr = bytes.NewReader(b)
	}
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if responseHeaders != nil {
		*responseHeaders = resp.Header.Clone()
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decodeAPIError(resp.StatusCode, data, resp.Header)
	}
	if out == nil || len(data) == 0 || string(data) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// Create posts a create body to path and returns the task id.
// When Client.Metadata is set, the request includes X-Meshy-Metadata,
// except on Creative Lab paths.
func (c *Client) Create(ctx context.Context, path string, body any) (string, error) {
	var headers map[string]string
	if c.Metadata != "" && !strings.Contains(path, "/creative-lab/") {
		headers = map[string]string{"X-Meshy-Metadata": c.Metadata}
	}
	for {
		var res CreateResult
		err := c.doJSON(ctx, http.MethodPost, path, nil, body, &res, headers)
		if delay, ok := retryAfterDelay(err); ok {
			if err := c.sleepRetry(ctx, delay); err != nil {
				return "", err
			}
			continue
		}
		if err != nil {
			return "", err
		}
		if res.ID != "" {
			return res.ID, nil
		}
		if res.Result == "" {
			return "", fmt.Errorf("create response missing task id")
		}
		return res.Result, nil
	}
}

// Get retrieves a task by path (including id).
func (c *Client) Get(ctx context.Context, path string) (Task, error) {
	t, _, err := c.getTask(ctx, path)
	return t, err
}

func (c *Client) getTask(ctx context.Context, path string) (Task, time.Duration, error) {
	var t Task
	var headers http.Header
	err := c.doJSONHeaders(ctx, http.MethodGet, path, nil, nil, &t, nil, &headers)
	return t, retryAfter(headers), err
}

func retryAfter(headers http.Header) time.Duration {
	value := headers.Get("Retry-After")
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if until, err := http.ParseTime(value); err == nil {
		if delay := time.Until(until); delay > 0 {
			return delay
		}
	}
	return 0
}

// retryAfterDelay reports how long to wait before repeating an HTTP 429.
func retryAfterDelay(err error) (time.Duration, bool) {
	apiErr, ok := err.(*APIError)
	if !ok || apiErr == nil || apiErr.StatusCode != http.StatusTooManyRequests {
		return 0, false
	}
	if apiErr.RetryAfter > 0 {
		return apiErr.RetryAfter, true
	}
	return time.Second, true
}

func (c *Client) sleepRetry(ctx context.Context, delay time.Duration) error {
	if c.OnRetry != nil {
		c.OnRetry(delay)
	}
	if c.retryWait != nil {
		return c.retryWait(ctx, delay)
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// TaskPage preserves the v2 pagination indicator.
type TaskPage struct {
	Data    []Task `json:"data"`
	HasMore bool   `json:"has_more"`
}

// ListResource reads core task types through the shared v2 collection.
// Creative Lab keeps its original collection route and array response.
func (c *Client) ListResource(ctx context.Context, res Resource, pageNum, pageSize int, sortBy string) (TaskPage, error) {
	q := pageQuery(pageNum, pageSize, sortBy)
	path := res.Path
	if !res.Legacy() {
		path = "/openapi/v2/tasks"
		q.Set("type", res.TaskType())
	}
	return c.listPage(ctx, path, q)
}

func (c *Client) listPage(ctx context.Context, path string, q url.Values) (TaskPage, error) {
	if strings.Contains(path, "/creative-lab/") {
		var tasks []Task
		err := c.doJSON(ctx, http.MethodGet, path, q, nil, &tasks, nil)
		return TaskPage{Data: tasks}, err
	}
	var page TaskPage
	err := c.doJSON(ctx, http.MethodGet, path, q, nil, &page, nil)
	return page, err
}

// List retrieves a page of tasks.
func (c *Client) List(ctx context.Context, path string, pageNum, pageSize int) ([]Task, error) {
	return c.ListSorted(ctx, path, pageNum, pageSize, "")
}

// ListSorted retrieves a page of tasks. sortBy is the sort_by query value
// (a leading "-" sorts descending). Empty sortBy omits the parameter.
func (c *Client) ListSorted(ctx context.Context, path string, pageNum, pageSize int, sortBy string) ([]Task, error) {
	return c.listQuery(ctx, path, pageQuery(pageNum, pageSize, sortBy))
}

func pageQuery(pageNum, pageSize int, sortBy string) url.Values {
	q := url.Values{}
	if pageNum > 0 {
		q.Set("page_num", strconv.Itoa(pageNum))
	}
	if pageSize > 0 {
		q.Set("page_size", strconv.Itoa(pageSize))
	}
	if sortBy != "" {
		q.Set("sort_by", sortBy)
	}
	return q
}

func (c *Client) listQuery(ctx context.Context, path string, q url.Values) ([]Task, error) {
	page, err := c.listPage(ctx, path, q)
	return page.Data, err
}

// UsageFilter selects GET /openapi/v2/usage/tasks.
// Times are RFC 3339 strings passed through to the API.
type UsageFilter struct {
	PageNum   int
	PageSize  int
	SortBy    string
	StartTime string
	EndTime   string
	Endpoints string
	Status    string
	Sources   string
}

// ListUsage returns a page of usage records (Studio and Enterprise keys).
func (c *Client) ListUsage(ctx context.Context, f UsageFilter) (TaskPage, error) {
	q := pageQuery(f.PageNum, f.PageSize, f.SortBy)
	if f.StartTime != "" {
		q.Set("start_time", f.StartTime)
	}
	if f.EndTime != "" {
		q.Set("end_time", f.EndTime)
	}
	if f.Endpoints != "" {
		q.Set("endpoints", f.Endpoints)
	}
	if f.Status != "" {
		q.Set("status", f.Status)
	}
	if f.Sources != "" {
		q.Set("sources", f.Sources)
	}
	return c.listPage(ctx, "/openapi/v2/usage/tasks", q)
}

// ListResourceAll follows has_more from pageNum until the last page.
func (c *Client) ListResourceAll(ctx context.Context, res Resource, pageNum, pageSize int, sortBy string) (TaskPage, error) {
	return c.collectPages(ctx, pageNum, func(n int) (TaskPage, error) {
		return c.ListResource(ctx, res, n, pageSize, sortBy)
	})
}

// ListUsageAll follows has_more from the filter's page until the last page.
func (c *Client) ListUsageAll(ctx context.Context, f UsageFilter) (TaskPage, error) {
	return c.collectPages(ctx, f.PageNum, func(n int) (TaskPage, error) {
		f.PageNum = n
		return c.ListUsage(ctx, f)
	})
}

func (c *Client) collectPages(ctx context.Context, start int, fetch func(page int) (TaskPage, error)) (TaskPage, error) {
	if start < 1 {
		start = 1
	}
	var combined TaskPage
	for pageNum := start; ; pageNum++ {
		if err := ctx.Err(); err != nil {
			return TaskPage{}, err
		}
		page, err := fetch(pageNum)
		if err != nil {
			return TaskPage{}, err
		}
		if pageNum == start && !page.HasMore {
			return page, nil
		}
		combined.Data = append(combined.Data, page.Data...)
		if !page.HasMore || len(page.Data) == 0 {
			return combined, nil
		}
	}
}

// AnimationLibraryQuery filters GET /openapi/v2/animations/library.
type AnimationLibraryQuery struct {
	Search      string
	Category    string
	SubCategory string
	ActionIDs   string
}

// AnimationLibrary returns the raw JSON catalog of preset actions.
func (c *Client) AnimationLibrary(ctx context.Context, q AnimationLibraryQuery) (json.RawMessage, error) {
	v := url.Values{}
	if q.Search != "" {
		v.Set("search", q.Search)
	}
	if q.Category != "" {
		v.Set("category", q.Category)
	}
	if q.SubCategory != "" {
		v.Set("sub_category", q.SubCategory)
	}
	if q.ActionIDs != "" {
		v.Set("action_ids", q.ActionIDs)
	}
	var raw json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, "/openapi/v2/animations/library", v, nil, &raw, nil); err != nil {
		return nil, err
	}
	return raw, nil
}

// Delete deletes a task.
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.doJSON(ctx, http.MethodDelete, path, nil, nil, nil, nil)
}

// GetBalance returns account balance.
func (c *Client) GetBalance(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/openapi/v2/balance", nil, nil, &out, nil); err != nil {
		return nil, err
	}
	return out, nil
}

// Download fetches a URL's body (e.g. model asset). Auth is not required for CDN URLs.
func (c *Client) Download(ctx context.Context, assetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, decodeAPIError(resp.StatusCode, data, resp.Header)
	}
	return data, nil
}

// WaitOptions controls polling.
type WaitOptions struct {
	Interval time.Duration
	Timeout  time.Duration
	OnUpdate func(Task)
}

// Wait polls Get until terminal status or timeout.
func (c *Client) Wait(ctx context.Context, path string, opts WaitOptions) (Task, error) {
	if opts.Interval <= 0 {
		opts.Interval = 5 * time.Second
	}
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	var last Task
	for {
		t, delay, err := c.getTask(ctx, path)
		if wait, ok := retryAfterDelay(err); ok {
			if err := c.sleepRetry(ctx, wait); err != nil {
				return last, err
			}
			continue
		}
		if err != nil {
			return last, err
		}
		last = t
		if opts.OnUpdate != nil {
			opts.OnUpdate(t)
		}
		if t.Terminal() {
			return t, nil
		}
		if delay < opts.Interval {
			delay = opts.Interval
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return t, ctx.Err()
		case <-timer.C:
		}
	}
}

// WaitStream connects to the SSE stream at path (usually …/:id/stream) until terminal status.
// Falls back to poll Wait if the stream cannot be opened.
func (c *Client) WaitStream(ctx context.Context, streamPath string, opts WaitOptions) (Task, error) {
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
		opts.Timeout = 0 // Fallback polling shares the same deadline.
	}
	if c.APIKey == "" {
		return nil, fmt.Errorf("missing API key: set --api-key, MESHY_API_KEY, or `meshy config set api_key <key>`")
	}
	u := c.BaseURL + streamPath

	// Streaming needs a client without a short overall Timeout (or with long enough).
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	// If the shared client has a short Timeout, clone without it for SSE.
	if httpClient.Timeout > 0 && httpClient.Timeout < 30*time.Minute {
		clone := *httpClient
		clone.Timeout = 0
		httpClient = &clone
	}

	var resp *http.Response
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("Accept", "text/event-stream")
		resp, err = httpClient.Do(req)
		if err != nil {
			// fall back to polling the non-stream path
			base := strings.TrimSuffix(streamPath, "/stream")
			return c.Wait(ctx, base, opts)
		}
		if resp.StatusCode != http.StatusTooManyRequests {
			break
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		apiErr := decodeAPIError(resp.StatusCode, data, resp.Header)
		delay, ok := retryAfterDelay(apiErr)
		if !ok {
			return nil, apiErr
		}
		if err := c.sleepRetry(ctx, delay); err != nil {
			return nil, err
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		// Some resources may not support stream yet
		if resp.StatusCode == 404 || resp.StatusCode == 405 {
			base := strings.TrimSuffix(streamPath, "/stream")
			return c.Wait(ctx, base, opts)
		}
		return nil, decodeAPIError(resp.StatusCode, data, resp.Header)
	}

	scanner := bufio.NewScanner(resp.Body)
	// SSE payloads can be large (full task objects)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 4*1024*1024)

	var last Task
	event := ""
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var t Task
		dec := json.NewDecoder(strings.NewReader(payload))
		dec.UseNumber()
		if err := dec.Decode(&t); err != nil {
			continue
		}
		if event == "error" {
			get := func(key string) string { value, _ := t[key].(string); return value }
			code := 0
			if value, ok := t["status_code"].(json.Number); ok {
				n, _ := value.Int64()
				code = int(n)
			}
			return last, &APIError{StatusCode: code, Body: payload, Type: get("type"), Code: get("code"), Message: get("message"), DocURL: get("doc_url")}
		}
		last = t
		if opts.OnUpdate != nil {
			opts.OnUpdate(t)
		}
		if t.Terminal() {
			return t, nil
		}
	}
	if err := scanner.Err(); err != nil {
		if last != nil && last.Terminal() {
			return last, nil
		}
		// stream dropped mid-flight — poll once for final state
		base := strings.TrimSuffix(streamPath, "/stream")
		return c.Wait(ctx, base, opts)
	}
	if last != nil {
		if last.Terminal() {
			return last, nil
		}
		base := strings.TrimSuffix(streamPath, "/stream")
		return c.Wait(ctx, base, opts)
	}
	base := strings.TrimSuffix(streamPath, "/stream")
	return c.Wait(ctx, base, opts)
}
