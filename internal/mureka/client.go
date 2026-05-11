package mureka

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client

	// SongGenerateVocalFieldName is the JSON key for vocal id on song/generate (default "vocal_id").
	// If empty, SongGenerateBody still sends vocal_id using the official key name.
	SongGenerateVocalFieldName string
}

func NewClientFromEnv() (*Client, error) {
	baseURL := strings.TrimSpace(os.Getenv("MUREKA_API_URL"))
	if baseURL == "" {
		baseURL = "https://api.mureka.ai"
	}
	key := strings.TrimSpace(os.Getenv("MUREKA_API_KEY"))
	if key == "" {
		return nil, errors.New("missing MUREKA_API_KEY")
	}
	vocalField := strings.TrimSpace(os.Getenv("MUREKA_SONG_VOCAL_FIELD"))
	if vocalField == "" {
		// Best guess; can be overridden without code changes.
		vocalField = "vocal_id"
	}

	return &Client{
		BaseURL: baseURL,
		APIKey:  key,
		HTTPClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		SongGenerateVocalFieldName: vocalField,
	}, nil
}

func (c *Client) endpoint(path string) (string, error) {
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	return u.String(), nil
}

type APIError struct {
	HTTPStatus int
	TraceID    string
	Message    string
	Body       []byte
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = "mureka api error"
	}
	if e.TraceID != "" {
		return fmt.Sprintf("%s (http=%d trace_id=%s)", msg, e.HTTPStatus, e.TraceID)
	}
	return fmt.Sprintf("%s (http=%d)", msg, e.HTTPStatus)
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, out any) (*http.Response, []byte, error) {
	ep, err := c.endpoint(path)
	if err != nil {
		return nil, nil, err
	}
	var body io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return nil, nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, ep, body)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := parseAPIError(resp.StatusCode, raw)
		return resp, raw, apiErr
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp, raw, err
		}
	}
	return resp, raw, nil
}

func (c *Client) doMultipartFile(ctx context.Context, method, path, fieldName, filePath string, extraFields map[string]string, out any) (*http.Response, []byte, error) {
	ep, err := c.endpoint(path)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile(fieldName, filepath.Base(filePath))
	if err != nil {
		return nil, nil, err
	}
	if _, err := io.Copy(part, f); err != nil {
		return nil, nil, err
	}
	for k, v := range extraFields {
		_ = w.WriteField(k, v)
	}
	if err := w.Close(); err != nil {
		return nil, nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, ep, &buf)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := parseAPIError(resp.StatusCode, raw)
		return resp, raw, apiErr
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp, raw, err
		}
	}
	return resp, raw, nil
}

func parseAPIError(status int, raw []byte) error {
	var envelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		TraceID string `json:"trace_id"`
	}
	_ = json.Unmarshal(raw, &envelope)
	msg := strings.TrimSpace(envelope.Error.Message)
	if msg == "" {
		// Many non-JSON errors are plain text (e.g. "404 page not found").
		msg = strings.TrimSpace(string(raw))
	}
	return &APIError{
		HTTPStatus: status,
		TraceID:    envelope.TraceID,
		Message:    msg,
		Body:       raw,
	}
}

