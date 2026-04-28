package mureka

import (
	"context"
	"encoding/json"
)

func (c *Client) VocalClone(ctx context.Context, filePath string) (any, []byte, error) {
	// Response schema is "object" in docs; we return generic + raw for transparency.
	var resp any
	_, raw, err := c.doMultipartFile(ctx, "POST", "/v1/vocal/clone", "file", filePath, nil, &resp)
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

func (c *Client) SongGenerate(ctx context.Context, req SongGenerateRequest) (*TaskInfo, []byte, error) {
	body := map[string]any{
		"lyrics": req.Lyrics,
		"model":  req.Model,
		"prompt": req.Prompt,
	}
	if req.N > 0 {
		body["n"] = req.N
	}
	if req.VocalID != "" && c.SongGenerateVocalFieldName != "" {
		body[c.SongGenerateVocalFieldName] = req.VocalID
	}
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

