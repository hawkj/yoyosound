package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"yoyosound/internal/mureka"
	"yoyosound/internal/prompt"
	"yoyosound/internal/stylemap"
)

// murekaTestAPIKey is the default API key compiled into this demo (test key).
const murekaTestAPIKey = "op_68vkfovwogd10o380yiptd7yqstblewm2"

// maxSongLyricsRunes is the Mureka song/generate limit for the lyrics field.
const maxSongLyricsRunes = 3000

type uiState struct {
	mu sync.Mutex

	filePath string
	vocalID    string
	taskID   string
	audioURL string

	lastQueryRaw []byte
	logLines     []string

	requestSummary string
	promptFinal    string
	modelSelected  string
}

func main() {
	// Setting a stable app ID avoids preference warnings in Fyne.
	a := app.NewWithID("yoyosound.demo")
	w := a.NewWindow("YoyoSound Demo (Mureka)")
	w.Resize(fyne.NewSize(1000, 820))

	st := &uiState{}

	// Inputs
	fileLabel := widget.NewLabel("No file selected (optional)")
	vocalAudioHint := widget.NewLabel("Optional vocal sample (mp3 or m4a): purpose=vocal; API extracts vocal and uses about 15–30 seconds (excess trimmed), per Mureka upload docs. Ignored if Vocal ID below is non-empty.")
	vocalAudioHint.Wrapping = fyne.TextWrapWord
	vocalIDEntry := widget.NewEntry()
	vocalIDEntry.SetPlaceHolder("Paste vocal_id (e.g. from POST /v1/vocal/clone) — optional")
	vocalIDHint := widget.NewLabel("If set, this value is sent as vocal_id on song/generate and the vocal file upload step is skipped. If both this field and a local vocal file are set, only this vocal_id is used (clone / external flow wins). This main demo does not call the clone API yet; a separate tool to obtain vocal_id via vocal clone will come later.")
	vocalIDHint.Wrapping = fyne.TextWrapWord
	chooseBtn := widget.NewButton("Choose vocal sample (optional, mp3 / m4a)", func() {
		fd := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
			if err != nil {
				appendLog(st, fmt.Sprintf("file.open error: %v", err))
				return
			}
			if rc == nil {
				return
			}
			path := rc.URI().Path()
			_ = rc.Close()
			st.mu.Lock()
			st.filePath = path
			st.mu.Unlock()
			runOnUI(w, func() { fileLabel.SetText(path) })
			appendLog(st, "file.selected: "+path)
		}, w)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".m4a", ".mp3"}))
		fd.Show()
	})

	songTitleEntry := widget.NewEntry()
	songTitleEntry.SetPlaceHolder("e.g. Neon Streets")

	styleOptions := append([]string{prompt.NoStyleLabel}, stylemap.Labels()...)
	styleSelect := widget.NewSelect(styleOptions, func(string) {})
	styleSelect.SetSelected(prompt.NoStyleLabel)

	modelOptions := []string{"auto", "mureka-7.6", "mureka-o2", "mureka-8", "mureka-9"}
	modelSelect := widget.NewSelect(modelOptions, func(string) {})
	modelSelect.SetSelected("mureka-9")

	userPromptEntry := widget.NewMultiLineEntry()
	userPromptEntry.SetPlaceHolder("Extra direction (optional, e.g. hip-hop, more energy; merged with Style in API prompt; max 1024 chars total)")
	userPromptEntry.SetMinRowsVisible(3)

	userLyrics := widget.NewMultiLineEntry()
	userLyrics.SetPlaceHolder("Your lyrics here (required for song generation)")
	userLyrics.Enable()

	genLyricsBtn := widget.NewButton("Generate lyrics…", func() {
		showLyricsGenerateDialog(w, st, userLyrics)
	})

	lyricsLengthHint := widget.NewLabel("Lyrics must not exceed 3000 characters (Unicode code points), per the Mureka song API.")
	lyricsLengthHint.Wrapping = fyne.TextWrapWord

	// Outputs
	summaryBox := NewReadOnlyEntry(true)
	summaryBox.SetPlaceHolder("Request summary will appear here...")
	summaryBox.SetMinRowsVisible(14)

	lastPollBox := NewReadOnlyEntry(true)
	lastPollBox.SetPlaceHolder("Last poll snapshot will appear here...")
	lastPollBox.SetMinRowsVisible(5)

	logBox := NewReadOnlyEntry(true)
	logBox.SetPlaceHolder("Logs...")
	logBox.SetMinRowsVisible(8)

	audioURLLabel := NewReadOnlyEntry(false)
	audioURLLabel.SetPlaceHolder("audioUrl...")

	resultStatus := widget.NewLabel("")

	downloadBtn := widget.NewButton("Download...", func() {
		u := strings.TrimSpace(audioURLLabel.Text)
		if u == "" {
			return
		}
		save := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
			if err != nil {
				appendLog(st, fmt.Sprintf("download.save error: %v", err))
				return
			}
			if wc == nil {
				return
			}
			defer wc.Close()
			if err := downloadToWriter(u, wc); err != nil {
				appendLog(st, fmt.Sprintf("download error: %v", err))
				return
			}
			appendLog(st, "download.saved: "+wc.URI().Path())
		}, w)
		save.SetFileName(downloadDefaultFileName(songTitleEntry.Text))
		save.Show()
	})
	downloadBtn.Disable()

	copyBtn := widget.NewButton("Copy debug info", func() {
		txt := buildDebugInfo(st)
		w.Clipboard().SetContent(txt)
		appendLog(st, "debug.copied_to_clipboard")
	})

	copyPromptBtn := widget.NewButton("Copy promptFinal", func() {
		st.mu.Lock()
		p := strings.TrimSpace(st.promptFinal)
		st.mu.Unlock()
		if p == "" {
			appendLog(st, "promptFinal empty")
			return
		}
		w.Clipboard().SetContent(p)
		appendLog(st, "promptFinal.copied_to_clipboard")
	})

	copySummaryBtn := widget.NewButton("Copy summary", func() {
		st.mu.Lock()
		s := strings.TrimSpace(st.requestSummary)
		st.mu.Unlock()
		if s == "" {
			appendLog(st, "summary empty")
			return
		}
		w.Clipboard().SetContent(s)
		appendLog(st, "summary.copied_to_clipboard")
	})

	progress := widget.NewProgressBarInfinite()
	progress.Hide()

	generateBtn := widget.NewButton("Generate", nil)
	generateBtn.OnTapped = func() {
		go func() {
			runOnUI(w, func() {
				progress.Show()
				generateBtn.Disable()
			})
			defer func() {
				runOnUI(w, func() {
					progress.Hide()
					generateBtn.Enable()
				})
			}()

			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
			defer cancel()

			fail := func(title string, err error) {
				appendLog(st, "error: "+title+": "+err.Error())
				runOnUI(w, func() { dialog.ShowError(err, w) })
			}

			// New run should clear previous result state.
			st.mu.Lock()
			st.vocalID = ""
			st.taskID = ""
			st.audioURL = ""
			st.lastQueryRaw = nil
			st.requestSummary = ""
			st.promptFinal = ""
			st.modelSelected = ""
			st.mu.Unlock()
			runOnUI(w, func() {
				summaryBox.SetText("")
				lastPollBox.SetText("")
				audioURLLabel.SetText("")
				downloadBtn.Disable()
				resultStatus.SetText("")
			})

			fp := strings.TrimSpace(func() string { st.mu.Lock(); defer st.mu.Unlock(); return st.filePath }())
			pastedVocalID := strings.TrimSpace(vocalIDEntry.Text)
			if fp != "" && pastedVocalID == "" {
				if err := validateVocalUpload(fp); err != nil {
					fail("invalid vocal audio", err)
					return
				}
			}

			c, err := newMurekaClient()
			if err != nil {
				fail("client init", err)
				return
			}

			in := prompt.Inputs{
				SongTitle:  songTitleEntry.Text,
				StyleLabel: styleSelect.Selected,
				UserPrompt: userPromptEntry.Text,
			}
			built, err := prompt.Build(in)
			if err != nil {
				fail("prompt template", err)
				return
			}
			st.mu.Lock()
			st.promptFinal = built.PromptFinal
			st.modelSelected = strings.TrimSpace(modelSelect.Selected)
			st.mu.Unlock()

			var vid string
			if pastedVocalID != "" {
				vid = pastedVocalID
				appendLog(st, "step.vocal: using pasted vocal_id (skipping files/upload)")
				if fp != "" {
					appendLog(st, "step.vocal.note: vocal file selected but ignored (pasted vocal_id takes precedence)")
				}
				appendLog(st, "vocal_id: "+vid)
				st.mu.Lock()
				st.vocalID = vid
				st.mu.Unlock()
			} else if fp != "" {
				appendLog(st, "step.vocal.upload: POST /v1/files/upload (purpose=vocal)")
				up, uRaw, err := c.FilesUpload(ctx, "vocal", fp)
				appendLog(st, "step.vocal.upload.raw: "+mureka.PrettyJSON(uRaw))
				if err != nil {
					fail("failed to upload vocal audio (files/upload)", err)
					return
				}
				vid = strings.TrimSpace(up.ID)
				if vid == "" {
					fail("vocal id is empty", fmt.Errorf("empty vocal id"))
					return
				}
				appendLog(st, "vocal_id: "+vid)
				st.mu.Lock()
				st.vocalID = vid
				st.mu.Unlock()
			} else {
				appendLog(st, "step.vocal: skipped (no pasted vocal_id, no vocal sample file)")
				st.mu.Lock()
				st.vocalID = ""
				st.mu.Unlock()
			}

			lyricsText := strings.TrimSpace(userLyrics.Text)
			if lyricsText == "" {
				fail("lyrics text is empty", fmt.Errorf("lyrics is required"))
				return
			}
			if n := utf8.RuneCountInString(lyricsText); n > maxSongLyricsRunes {
				fail("lyrics too long", fmt.Errorf("lyrics must be at most %d characters (got %d)", maxSongLyricsRunes, n))
				return
			}

			sgReq := mureka.SongGenerateRequest{
				Lyrics: lyricsText,
				Model:  strings.TrimSpace(modelSelect.Selected),
				Prompt: built.PromptFinal,
				N:      1,
			}
			if vid != "" {
				sgReq.VocalID = vid
			}

			sum := buildSummary(fp, pastedVocalID, in, built, c, sgReq)
			st.mu.Lock()
			st.requestSummary = sum
			st.mu.Unlock()
			runOnUI(w, func() { summaryBox.SetText(sum) })

			appendLog(st, "step.song.generate: POST /v1/song/generate")
			task, sRaw, err := c.SongGenerate(ctx, sgReq)
			appendLog(st, "step.song.generate.raw: "+mureka.PrettyJSON(sRaw))
			if err != nil {
				fail("song generation request failed", err)
				return
			}

			appendLog(st, fmt.Sprintf("task.id=%s status=%s model=%s trace_id=%s", task.ID, task.Status, task.Model, task.TraceID))
			st.mu.Lock()
			st.taskID = task.ID
			st.mu.Unlock()

			audioURL, err := pollSong(ctx, c, task.ID, func(snapshot string, raw []byte) {
				st.mu.Lock()
				st.lastQueryRaw = raw
				st.mu.Unlock()
				runOnUI(w, func() { lastPollBox.SetText(snapshot) })
			}, func(line string) {
				appendLog(st, line)
			})
			if err != nil {
				fail("song generation failed during polling", err)
				return
			}

			st.mu.Lock()
			st.audioURL = audioURL
			st.mu.Unlock()

			runOnUI(w, func() {
				audioURLLabel.SetText(audioURL)
				downloadBtn.Enable()
				resultStatus.SetText("Success: song generated. Click Download to save.")
				dialog.ShowInformation("Success", "Song generated successfully.\nClick Download to save it.", w)
			})
			appendLog(st, "done.audioUrl: "+audioURL)
		}()
	}

	// Keep logBox updated
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	go func() {
		for range ticker.C {
			lines := func() []string {
				st.mu.Lock()
				defer st.mu.Unlock()
				cp := make([]string, len(st.logLines))
				copy(cp, st.logLines)
				return cp
			}()
			runOnUI(w, func() {
				logBox.SetText(strings.Join(lines, "\n"))
			})
		}
	}()

	formLeft := container.NewVBox(
		chooseBtn,
		vocalAudioHint,
		fileLabel,
		widget.NewSeparator(),
		widget.NewLabel("Vocal ID (optional)"),
		vocalIDEntry,
		vocalIDHint,
		widget.NewSeparator(),
		widget.NewForm(
			widget.NewFormItem("Song Title", songTitleEntry),
			widget.NewFormItem("Style", styleSelect),
			widget.NewFormItem("Model", modelSelect),
		),
		widget.NewSeparator(),
		widget.NewLabel("Extra direction (optional)"),
		userPromptEntry,
		widget.NewSeparator(),
		container.NewHBox(
			widget.NewLabel("Lyrics (required)"),
			layout.NewSpacer(),
			genLyricsBtn,
		),
		lyricsLengthHint,
		userLyrics,
		widget.NewSeparator(),
		widget.NewLabel("Result"),
		resultStatus,
		downloadBtn,
	)

	actions := container.NewHBox(generateBtn, layout.NewSpacer(), progress, copyPromptBtn, copySummaryBtn, copyBtn)

	summaryScroll := container.NewScroll(summaryBox)
	rightTop := container.NewBorder(
		container.NewVBox(
			actions,
			widget.NewSeparator(),
			widget.NewLabel("Request summary (exact song/generate JSON + context)"),
		),
		nil, nil, nil,
		summaryScroll,
	)

	rightBottom := container.NewVBox(
		widget.NewSeparator(),
		widget.NewLabel("Last poll snapshot"),
		container.NewScroll(lastPollBox),
		widget.NewSeparator(),
		widget.NewLabel("Logs"),
		container.NewScroll(logBox),
	)

	rightSplit := container.NewVSplit(rightTop, rightBottom)
	rightSplit.SetOffset(0.58)

	root := container.NewHSplit(formLeft, rightSplit)
	root.SetOffset(0.35)
	w.SetContent(root)
	w.ShowAndRun()
}

func showLyricsGenerateDialog(w fyne.Window, st *uiState, lyricsBox *widget.Entry) {
	promptEntry := widget.NewMultiLineEntry()
	promptEntry.SetMinRowsVisible(16)
	promptEntry.Wrapping = fyne.TextWrapWord

	statusLbl := widget.NewLabel("")
	statusLbl.Wrapping = fyne.TextWrapWord

	cancelBtn := widget.NewButton("Cancel", nil)
	genBtn := widget.NewButton("Generate", nil)

	promptScroll := container.NewScroll(promptEntry)
	body := container.NewBorder(nil, statusLbl, nil, nil, promptScroll)

	d := dialog.NewCustomWithoutButtons("Generate lyrics", body, w)
	d.SetButtons([]fyne.CanvasObject{cancelBtn, genBtn})

	cancelBtn.OnTapped = func() { d.Hide() }

	genBtn.OnTapped = func() {
		p := strings.TrimSpace(promptEntry.Text)
		if p == "" {
			statusLbl.SetText("Prompt cannot be empty.")
			return
		}
		go func() {
			runOnUI(w, func() {
				genBtn.Disable()
				cancelBtn.Disable()
				statusLbl.SetText("Generating…")
			})
			defer runOnUI(w, func() {
				genBtn.Enable()
				cancelBtn.Enable()
			})

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()

			c, err := newMurekaClient()
			if err != nil {
				runOnUI(w, func() {
					statusLbl.SetText("Client error: " + err.Error())
					dialog.ShowError(err, w)
				})
				return
			}

			appendLog(st, "step.lyrics.generate: POST /v1/lyrics/generate")
			out, raw, err := c.LyricsGenerate(ctx, p)
			appendLog(st, "step.lyrics.generate.raw: "+mureka.PrettyJSON(raw))
			if err != nil {
				runOnUI(w, func() {
					statusLbl.SetText("Request failed: " + err.Error())
					dialog.ShowError(err, w)
				})
				return
			}
			ly := strings.TrimSpace(out.Lyrics)
			if ly == "" {
				runOnUI(w, func() {
					statusLbl.SetText("API returned empty lyrics.")
					dialog.ShowError(fmt.Errorf("empty lyrics in response"), w)
				})
				return
			}
			if utf8.RuneCountInString(ly) > maxSongLyricsRunes {
				runOnUI(w, func() {
					statusLbl.SetText(fmt.Sprintf("Generated lyrics exceed %d characters; shorten the prompt or edit manually.", maxSongLyricsRunes))
					dialog.ShowError(fmt.Errorf("lyrics from API are longer than %d characters", maxSongLyricsRunes), w)
				})
				return
			}

			title := strings.TrimSpace(out.Title)
			appendLog(st, "lyrics.generate.title: "+title)
			runOnUI(w, func() {
				lyricsBox.SetText(ly)
				d.Hide()
				if title != "" {
					dialog.ShowInformation("Lyrics generated", "Title: "+title+"\n\nLyrics have been filled into the lyrics box.", w)
				} else {
					dialog.ShowInformation("Lyrics generated", "Lyrics have been filled into the lyrics box.", w)
				}
			})
		}()
	}

	// Larger default dialog (clamped to parent window). Resize before Show so desired size is applied on open.
	canvasSize := w.Canvas().Size()
	dlgW := float32(720)
	dlgH := float32(520)
	if canvasSize.Width > 0 && canvasSize.Width < dlgW+48 {
		dlgW = canvasSize.Width - 48
	}
	if canvasSize.Height > 0 && canvasSize.Height < dlgH+48 {
		dlgH = canvasSize.Height - 48
	}
	if dlgW < 320 {
		dlgW = 320
	}
	if dlgH < 280 {
		dlgH = 280
	}
	d.Resize(fyne.NewSize(dlgW, dlgH))
	d.Show()
}

func runOnUI(_ fyne.Window, fn func()) {
	// Fyne UI updates must run on the main thread.
	// We only call this from background goroutines.
	fyne.Do(fn)
}

func appendLog(st *uiState, line string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	ts := time.Now().Format("15:04:05")
	st.logLines = append(st.logLines, fmt.Sprintf("[%s] %s", ts, line))
}

func newMurekaClient() (*mureka.Client, error) {
	// Priority: MUREKA_API_KEY env, then dotenv files, then baked-in test key.
	if os.Getenv("MUREKA_API_KEY") == "" {
		_ = loadDotEnv(dotEnvCandidatePaths())
	}
	if os.Getenv("MUREKA_API_KEY") == "" {
		_ = os.Setenv("MUREKA_API_KEY", murekaTestAPIKey)
	}
	return mureka.NewClientFromEnv()
}

func dotEnvCandidatePaths() []string {
	paths := []string{"./.env", "./doc/.env"}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		paths = append(paths,
			filepath.Join(dir, ".env"),
			filepath.Join(dir, "doc", ".env"),
			filepath.Join(dir, "..", "doc", ".env"),
		)
	}
	return paths
}

func loadDotEnv(paths []string) error {
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		lines := strings.Split(string(b), "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			// Support KEY=VALUE (preferred).
			if i := strings.Index(line, "="); i > 0 {
				k := strings.TrimSpace(line[:i])
				v := strings.TrimSpace(line[i+1:])
				v = strings.Trim(v, `"'`)
				if k != "" && v != "" && os.Getenv(k) == "" {
					_ = os.Setenv(k, v)
				}
				continue
			}
			// Support legacy "key: value" format.
			if i := strings.Index(line, ":"); i > 0 {
				k := strings.TrimSpace(line[:i])
				v := strings.TrimSpace(line[i+1:])
				v = strings.Trim(v, `"'`)
				// Normalize known key name.
				if strings.EqualFold(k, "key") {
					k = "MUREKA_API_KEY"
				}
				if k != "" && v != "" && os.Getenv(k) == "" {
					_ = os.Setenv(k, v)
				}
			}
		}
	}
	return nil
}

func buildSummary(filePath, pastedVocalID string, in prompt.Inputs, built prompt.Built, c *mureka.Client, sgReq mureka.SongGenerateRequest) string {
	var b strings.Builder

	fmt.Fprintf(&b, "=== UI / mapping (not all sent as JSON) ===\n")
	fmt.Fprintf(&b, "murekaBaseURL: %s\n", c.BaseURL)
	if strings.TrimSpace(pastedVocalID) != "" {
		fmt.Fprintf(&b, "vocal_id (pasted from UI): %s\n", pastedVocalID)
		if strings.TrimSpace(filePath) != "" {
			fmt.Fprintf(&b, "vocalFilePath (ignored; pasted vocal_id takes precedence): %s\n", filePath)
		}
		fmt.Fprintf(&b, "vocalUpload: skipped (using pasted vocal_id)\n")
	} else if strings.TrimSpace(filePath) != "" {
		fi, _ := os.Stat(filePath)
		fmt.Fprintf(&b, "vocalFilePath: %s\n", filePath)
		if fi != nil {
			fmt.Fprintf(&b, "vocalFileBytes: %d\n", fi.Size())
		}
		fmt.Fprintf(&b, "vocalUpload: POST /v1/files/upload (multipart/form-data)\n")
		fmt.Fprintf(&b, "  field purpose: vocal\n")
		fmt.Fprintf(&b, "  field file: @%s (binary body omitted here)\n", filePath)
	} else {
		fmt.Fprintf(&b, "vocalUpload: skipped (no file, no pasted vocal_id)\n")
	}
	fmt.Fprintf(&b, "songTitle (UI): %s\n", strings.TrimSpace(in.SongTitle))
	fmt.Fprintf(&b, "styleLabel (UI): %s\n", in.StyleLabel)
	if built.Style.ID != "" {
		fmt.Fprintf(&b, "styleId: %s\n", built.Style.ID)
	}
	fmt.Fprintf(&b, "styleMurekaPrompt (into template): %q\n", built.Style.MurekaPrompt)
	if up := in.UserPrompt; strings.TrimSpace(up) != "" {
		fmt.Fprintf(&b, "extraDirection (UI, full): %s\n", up)
	}
	fmt.Fprintf(&b, "promptFinal (after template + truncate): %s\n", built.PromptFinal)
	if built.PromptTruncated {
		fmt.Fprintf(&b, "promptTruncated: true (Mureka max %d runes)\n", prompt.MaxSongPromptRunes)
	}
	fmt.Fprintf(&b, "lyricsRuneCount: %d\n", utf8.RuneCountInString(sgReq.Lyrics))

	fmt.Fprintf(&b, "\n=== POST /v1/song/generate (exact JSON request body) ===\n")
	body := c.SongGenerateBody(sgReq)
	raw, err := json.MarshalIndent(body, "", "  ")
	if err != nil {
		fmt.Fprintf(&b, "(json marshal error: %v)\n", err)
	} else {
		b.Write(raw)
		b.WriteByte('\n')
	}
	return b.String()
}

func validateVocalUpload(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".m4a" && ext != ".mp3" {
		return fmt.Errorf("invalid file type %q (only .m4a/.mp3 supported for vocal upload)", ext)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("cannot stat file: %v", err)
	}
	const maxBytes = 10 * 1024 * 1024
	if fi.Size() > maxBytes {
		return fmt.Errorf("file too large (%d bytes); vocal upload must be < 10MB", fi.Size())
	}
	return nil
}

func pollSong(
	ctx context.Context,
	c *mureka.Client,
	taskID string,
	onSnapshot func(snapshot string, raw []byte),
	logf func(line string),
) (string, error) {
	interval := 2 * time.Second
	deadline := time.Now().Add(5 * time.Minute)
	var lastStatus string

	for {
		if time.Now().After(deadline) {
			return "", fmt.Errorf("timeout after %s", 5*time.Minute)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}

		resp, raw, err := c.SongQuery(ctx, taskID)
		if err != nil {
			// Simple backoff for transient errors.
			logf("song.query error: " + err.Error())
			time.Sleep(interval)
			continue
		}

		status := resp.Status
		if status == "" {
			status = "unknown"
		}
		if status != lastStatus {
			lastStatus = status
			logf(fmt.Sprintf("song.query status=%s model=%s trace_id=%s choices=%d", status, resp.Model, resp.TraceID, len(resp.Choices)))
		} else {
			logf(fmt.Sprintf("song.query status=%s choices=%d", status, len(resp.Choices)))
		}

		snap := buildSnapshot(resp, raw)
		onSnapshot(snap, raw)

		switch status {
		case "succeeded":
			for _, ch := range resp.Choices {
				if strings.TrimSpace(ch.URL) != "" {
					return ch.URL, nil
				}
			}
			return "", fmt.Errorf("succeeded but no choices.url found")
		case "failed", "cancelled", "timeouted":
			return "", fmt.Errorf("task ended with status=%s", status)
		default:
			time.Sleep(interval)
		}
	}
}

func buildSnapshot(resp *mureka.SongQueryResponse, raw []byte) string {
	firstURL := ""
	if len(resp.Choices) > 0 {
		firstURL = resp.Choices[0].URL
	}
	var b strings.Builder
	fmt.Fprintf(&b, "status: %s\n", resp.Status)
	if resp.Model != "" {
		fmt.Fprintf(&b, "model: %s\n", resp.Model)
	}
	if resp.TraceID != "" {
		fmt.Fprintf(&b, "trace_id: %s\n", resp.TraceID)
	}
	fmt.Fprintf(&b, "choices_count: %d\n", len(resp.Choices))
	if firstURL != "" {
		fmt.Fprintf(&b, "first_choice_url: %s\n", firstURL)
	}
	fmt.Fprintf(&b, "\nraw:\n%s\n", mureka.PrettyJSON(raw))
	return b.String()
}

func sanitizeDownloadStem(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			b.WriteRune('_')
		case '\x00':
			continue
		default:
			if r < 32 {
				b.WriteRune('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	out := strings.Trim(b.String(), " ._\t")
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	const maxStemRunes = 120
	r := []rune(out)
	if len(r) > maxStemRunes {
		out = string(r[:maxStemRunes])
	}
	return strings.Trim(out, "._")
}

// downloadDefaultFileName: "{title}_{YYYYMMDD}_{HHMM}.mp3" when Song Title is non-empty after sanitize; else "{YYYYMMDD}_{HHMM}.mp3".
func downloadDefaultFileName(songTitle string) string {
	ts := time.Now().Format("20060102_1504")
	stem := sanitizeDownloadStem(songTitle)
	if stem == "" {
		return ts + ".mp3"
	}
	return stem + "_" + ts + ".mp3"
}

func downloadToWriter(u string, w io.Writer) error {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("download http=%d body=%s", resp.StatusCode, string(b))
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

func buildDebugInfo(st *uiState) string {
	st.mu.Lock()
	defer st.mu.Unlock()
	var b strings.Builder
	b.WriteString("=== Request Summary ===\n")
	b.WriteString(st.requestSummary)
	b.WriteString("\n=== Runtime IDs ===\n")
	fmt.Fprintf(&b, "vocal_id: %s\n", st.vocalID)
	fmt.Fprintf(&b, "taskId: %s\n", st.taskID)
	fmt.Fprintf(&b, "audioUrl: %s\n", st.audioURL)
	if strings.TrimSpace(st.modelSelected) != "" {
		fmt.Fprintf(&b, "modelSelected: %s\n", st.modelSelected)
	}
	b.WriteString("\n=== Last Query Raw ===\n")
	if len(st.lastQueryRaw) > 0 {
		b.WriteString(mureka.PrettyJSON(st.lastQueryRaw))
		b.WriteString("\n")
	}
	b.WriteString("\n=== Logs ===\n")
	for _, line := range st.logLines {
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

