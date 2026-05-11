package mureka

import (
	"context"
	"encoding/json"
	"strings"
)

func (c *Client) VocalClone(ctx context.Context, filePath string) (any, []byte, error) {
	// Vocal cloning endpoint path can differ between doc versions.
	// We follow Mureka support's guidance: POST /v1/song/vocal-clone.
	// Response schema is "object" in docs; we return generic + raw for transparency.
	var resp any
	_, raw, err := c.doMultipartFile(ctx, "POST", "/v1/song/vocal-clone", "file", filePath, nil, &resp)
	return resp, raw, err
}

func (c *Client) FilesUpload(ctx context.Context, purpose, filePath string) (*FilesUploadResponse, []byte, error) {
	var out FilesUploadResponse
	_, raw, err := c.doMultipartFile(ctx, "POST", "/v1/files/upload", "file", filePath, map[string]string{
		"purpose": purpose,
	}, &out)
	if err != nil {
		return nil, raw, err
	}
	return &out, raw, nil
}

func (c *Client) LyricsGenerate(ctx context.Context, prompt string) (*LyricsGenerateResponse, []byte, error) {
	var out LyricsGenerateResponse
	_, raw, err := c.doJSON(ctx, "POST", "/v1/lyrics/generate", LyricsGenerateRequest{Prompt: prompt}, &out)
	if err != nil {
		return nil, raw, err
	}
	return &out, raw, nil
}

// SongGenerateBody returns the exact JSON object fields sent to POST /v1/song/generate
// (same shape as the wire request body).
func (c *Client) SongGenerateBody(req SongGenerateRequest) map[string]any {
	body := map[string]any{
		"lyrics": req.Lyrics,
		"model":  req.Model,
		"prompt": req.Prompt,
	}
	if req.N > 0 {
		body["n"] = req.N
	}
	if vid := strings.TrimSpace(req.VocalID); vid != "" {
		key := strings.TrimSpace(c.SongGenerateVocalFieldName)
		if key == "" {
			key = "vocal_id"
		}
		body[key] = vid
	}
	if strings.TrimSpace(req.ReferenceID) != "" {
		body["reference_id"] = strings.TrimSpace(req.ReferenceID)
	}
	return body
}

// SongGenerateBodyJSON is SongGenerateBody marshaled with json.MarshalIndent for display/logging.
func (c *Client) SongGenerateBodyJSON(req SongGenerateRequest) (string, error) {
	b, err := json.MarshalIndent(c.SongGenerateBody(req), "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (c *Client) SongGenerate(ctx context.Context, req SongGenerateRequest) (*TaskInfo, []byte, error) {
	body := c.SongGenerateBody(req)
	var out TaskInfo
	_, raw, err := c.doJSON(ctx, "POST", "/v1/song/generate", body, &out)
	if err != nil {
		return nil, raw, err
	}
	return &out, raw, nil
}

func (c *Client) SongQuery(ctx context.Context, taskID string) (*SongQueryResponse, []byte, error) {
	var out SongQueryResponse
	_, raw, err := c.doJSON(ctx, "GET", "/v1/song/query/"+taskID, nil, &out)
	if err != nil {
		return nil, raw, err
	}

	// Some responses may not echo id; keep taskID around if missing.
	if out.ID == "" {
		out.ID = taskID
	}
	return &out, raw, nil
}

func PrettyJSON(raw []byte) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return string(raw)
	}
	return string(b)
}

