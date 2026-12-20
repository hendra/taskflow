package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/hendra/taskflow/pkg/taskflow"
)

type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

func New(baseURL, apiKey string) *Client {
	return &Client{BaseURL: baseURL, APIKey: apiKey, HTTPClient: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(res.Body)
		return fmt.Errorf("taskflow api %s %s: %d: %s", method, path, res.StatusCode, string(b))
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

func (c *Client) SubmitJob(ctx context.Context, projectID string, req taskflow.CreateJobRequest) (*taskflow.Job, error) {
	var resp struct {
		Data taskflow.Job `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v1/projects/"+projectID+"/jobs", req, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

func (c *Client) GetJob(ctx context.Context, projectID, jobID string) (*taskflow.Job, error) {
	var resp struct {
		Data taskflow.Job `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/projects/"+projectID+"/jobs/"+jobID, nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

func (c *Client) RetryJob(ctx context.Context, projectID, jobID string) (*taskflow.Job, error) {
	var resp struct {
		Data taskflow.Job `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v1/projects/"+projectID+"/jobs/"+jobID+"/retry", map[string]any{}, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

func (c *Client) CancelJob(ctx context.Context, projectID, jobID string) (*taskflow.Job, error) {
	var resp struct {
		Data taskflow.Job `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v1/projects/"+projectID+"/jobs/"+jobID+"/cancel", map[string]any{}, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}
