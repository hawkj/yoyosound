package prompt

import (
	"strings"

	"yoyosound/internal/stylemap"
)

type Inputs struct {
	Theme    string
	StyleLabel string
	Mood     string
	Language string
}

type Built struct {
	Style stylemap.Style
	PromptFinal string
}

func Build(in Inputs) Built {
	style, _ := stylemap.ByLabel(in.StyleLabel)

	// Default: style prompt only (keep Theme out of upstream prompt).
	parts := []string{}
	if strings.TrimSpace(style.MurekaPrompt) != "" {
		parts = append(parts, strings.TrimSpace(style.MurekaPrompt))
	}
	// Keep other meta out for now; can be enabled later without UI changes.
	promptFinal := strings.Join(parts, ", ")
	return Built{
		Style: style,
		PromptFinal: promptFinal,
	}
}

