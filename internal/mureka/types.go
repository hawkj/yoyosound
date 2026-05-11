package mureka

type LyricsGenerateRequest struct {
	Prompt string `json:"prompt"`
}

type LyricsGenerateResponse struct {
	Title string `json:"title"`
	Lyrics string `json:"lyrics"`
}

type SongGenerateRequest struct {
	Lyrics string `json:"lyrics"`
	Model  string `json:"model"`
	Prompt string `json:"prompt"`

	// VocalID is sent as vocal_id (from files/upload purpose=vocal), key from Client.SongGenerateVocalFieldName.
	VocalID string `json:"-"`

	// ReferenceID is sent as reference_id (from files/upload purpose=reference).
	ReferenceID string `json:"-"`

	// N is how many songs to generate (defaults to 2, maximum 3 on the API side).
	// We set it explicitly in demo to control cost.
	N int `json:"-"`
}

type FilesUploadResponse struct {
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	Bytes     int64  `json:"bytes"`
	CreatedAt int64  `json:"created_at"`
	Purpose   string `json:"purpose"`
	TraceID   string `json:"trace_id"`
}

type TaskInfo struct {
	ID        string `json:"id"`
	CreatedAt int64  `json:"created_at"`
	Model     string `json:"model"`
	Status    string `json:"status"`
	TraceID   string `json:"trace_id"`
}

type SongQueryChoice struct {
	URL string `json:"url"`
}

type SongQueryResponse struct {
	ID      string           `json:"id"`
	Status  string           `json:"status"`
	Model   string           `json:"model"`
	TraceID string           `json:"trace_id"`
	Choices []SongQueryChoice `json:"choices"`
}

