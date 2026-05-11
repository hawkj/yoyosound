package prompt

import (
	"bytes"
	"embed"
	"strings"
	"text/template"

	"yoyosound/internal/stylemap"
)

//go:embed song_prompt.tmpl
var songPromptFS embed.FS

var songPromptTmpl *template.Template

func init() {
	songPromptTmpl = template.Must(template.ParseFS(songPromptFS, "song_prompt.tmpl"))
}

type Inputs struct {
	SongTitle  string // UI only; not merged into API prompt (see song_prompt.tmpl).
	StyleLabel string
	// UserPrompt is free-form direction merged into the API prompt.
	UserPrompt string
}

// SongPromptVars is passed to the embedded song_prompt.tmpl.
type SongPromptVars struct {
	Style      string // Mureka style line (from stylemap.Style.MurekaPrompt)
	UserPrompt string
}

type Built struct {
	Style           stylemap.Style
	PromptFinal     string
	PromptTruncated bool
}

// MaxSongPromptRunes is the Mureka song/generate limit for the prompt field.
const MaxSongPromptRunes = 1024

// NoStyleLabel is the Style dropdown option meaning no style (empty Mureka prompt).
const NoStyleLabel = "No Style"

func truncateRunes(s string, max int) (out string, truncated bool) {
	if max <= 0 {
		return "", len([]rune(s)) > 0
	}
	r := []rune(s)
	if len(r) <= max {
		return s, false
	}
	return string(r[:max]), true
}

// Build renders song_prompt.tmpl with style (Mureka prompt) and user_prompt, then truncates for the API.
func Build(in Inputs) (Built, error) {
	var style stylemap.Style
	if lab := strings.TrimSpace(in.StyleLabel); lab != "" && lab != NoStyleLabel {
		style, _ = stylemap.ByLabel(in.StyleLabel)
	}
	vars := SongPromptVars{
		Style:      strings.TrimSpace(style.MurekaPrompt),
		UserPrompt: strings.TrimSpace(in.UserPrompt),
	}
	var buf bytes.Buffer
	if err := songPromptTmpl.Execute(&buf, vars); err != nil {
		return Built{}, err
	}
	joined := strings.TrimSpace(buf.String())
	promptFinal, truncated := truncateRunes(joined, MaxSongPromptRunes)
	return Built{
		Style:           style,
		PromptFinal:     promptFinal,
		PromptTruncated: truncated,
	}, nil
}
