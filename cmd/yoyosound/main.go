package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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

// Build-time injection (recommended): go build -ldflags "-X main.builtinAPIKey=op_xxx"
var builtinAPIKey string

type uiState struct {
	mu sync.Mutex

	filePath string
	vocalID  string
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
	w.Resize(fyne.NewSize(900, 700))

	st := &uiState{}

	// Inputs
	fileLabel := widget.NewLabel("No file selected")
	chooseBtn := widget.NewButton("Choose vocal sample (mp3/m4a)", func() {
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

	themeEntry := widget.NewEntry()
	themeEntry.SetPlaceHolder("Theme (e.g. 生日祝福)")
	themeEntry.SetText("你好世界，写给某个曾并肩的人：霓虹街头、晚风、重启、坚持")

	moodEntry := widget.NewEntry()
	moodEntry.SetPlaceHolder("Mood (e.g. warm)")
	moodEntry.SetText("warm")

	langEntry := widget.NewEntry()
	langEntry.SetPlaceHolder("Language (e.g. zh/en/ja)")
	langEntry.SetText("zh")

	styleSelect := widget.NewSelect(stylemap.Labels(), func(string) {})
	if len(stylemap.Styles) > 0 {
		styleSelect.SetSelected(stylemap.Styles[0].Label)
	}

	modelOptions := []string{"auto", "mureka-7.6", "mureka-o2", "mureka-8", "mureka-9"}
	modelSelect := widget.NewSelect(modelOptions, func(string) {})
	modelSelect.SetSelected("auto")

	userLyrics := widget.NewMultiLineEntry()
	userLyrics.SetPlaceHolder("Your lyrics here (used when mode=User)")
	userLyrics.SetText(strings.TrimSpace(`
你好世界，晚风吹过街
我把心事写在灯火边
人海里我们擦肩一瞬间
却像回声在胸口盘旋
`))
	userLyrics.Enable()

	// Outputs
	summaryBox := NewReadOnlyEntry(true)
	summaryBox.SetPlaceHolder("Request summary will appear here...")

	lastPollBox := NewReadOnlyEntry(true)
	lastPollBox.SetPlaceHolder("Last poll snapshot will appear here...")

	logBox := NewReadOnlyEntry(true)
	logBox.SetPlaceHolder("Logs...")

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
		save.SetFileName("song.mp3")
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

			fp := func() string { st.mu.Lock(); defer st.mu.Unlock(); return st.filePath }()
			if strings.TrimSpace(fp) == "" {
				fail("please choose a vocal sample first", fmt.Errorf("no file selected"))
				return
			}
	if err := validateVocalSample(fp); err != nil {
				fail("invalid vocal sample", err)
		return
	}

			c, err := newMurekaClient()
			if err != nil {
				fail("client init", err)
				return
			}

			in := prompt.Inputs{
				Theme:      themeEntry.Text,
				StyleLabel: styleSelect.Selected,
				Mood:       moodEntry.Text,
				Language:   langEntry.Text,
			}
			built := prompt.Build(in)
			st.mu.Lock()
			st.promptFinal = built.PromptFinal
			st.modelSelected = strings.TrimSpace(modelSelect.Selected)
			st.mu.Unlock()

			// Summary (must show prompt)
			sum := buildSummary(fp, in, built, "User", userLyrics.Text, c, strings.TrimSpace(modelSelect.Selected), 1)
			st.mu.Lock()
			st.requestSummary = sum
			st.mu.Unlock()
			runOnUI(w, func() { summaryBox.SetText(sum) })

			appendLog(st, "step.vocal.upload: POST /v1/files/upload (purpose=vocal)")
			up, uRaw, err := c.FilesUpload(ctx, "vocal", fp)
			appendLog(st, "step.vocal.upload.raw: "+mureka.PrettyJSON(uRaw))
			if err != nil {
				fail("failed to upload vocal sample (files/upload)", err)
				return
			}
			vocalID := strings.TrimSpace(up.ID)
			if vocalID == "" {
				fail("files/upload returned empty id", fmt.Errorf("empty id"))
				return
			}
			appendLog(st, "vocal_id: "+vocalID)
			st.mu.Lock()
			st.vocalID = vocalID
			st.mu.Unlock()

			lyricsText := strings.TrimSpace(userLyrics.Text)
			if lyricsText == "" {
				fail("lyrics text is empty", fmt.Errorf("lyrics is required"))
				return
			}

			appendLog(st, "step.song.generate: POST /v1/song/generate")
			task, sRaw, err := c.SongGenerate(ctx, mureka.SongGenerateRequest{
				Lyrics:  lyricsText,
				Model:   strings.TrimSpace(modelSelect.Selected),
				Prompt:  built.PromptFinal,
				VocalID: vocalID,
				N:       1,
			})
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
		fileLabel,
		widget.NewSeparator(),
		widget.NewForm(
			widget.NewFormItem("Theme", themeEntry),
			widget.NewFormItem("Style", styleSelect),
			widget.NewFormItem("Model", modelSelect),
			widget.NewFormItem("Mood", moodEntry),
			widget.NewFormItem("Language", langEntry),
		),
		widget.NewSeparator(),
		widget.NewLabel("Lyrics (required)"),
		userLyrics,
		widget.NewSeparator(),
		widget.NewLabel("Result"),
		resultStatus,
		downloadBtn,
	)

	actions := container.NewHBox(generateBtn, layout.NewSpacer(), progress, copyPromptBtn, copySummaryBtn, copyBtn)

	right := container.NewVBox(
		actions,
		widget.NewSeparator(),
		widget.NewLabel("Request summary (prompt must be visible)"),
		summaryBox,
		widget.NewLabel("Last poll snapshot"),
		lastPollBox,
		widget.NewSeparator(),
		widget.NewLabel("Logs"),
		logBox,
	)

	root := container.NewHSplit(formLeft, right)
	root.Offset = 0.35
	w.SetContent(root)
	w.ShowAndRun()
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
	// Priority:
	// 1) Explicit env var (caller-provided)
	// 2) Local dotenv (for double-click runs)
	// 3) Build-time injected key (demo convenience)
	if os.Getenv("MUREKA_API_KEY") == "" {
		_ = loadDotEnv(dotEnvCandidatePaths())
	}
	if builtinAPIKey != "" && os.Getenv("MUREKA_API_KEY") == "" {
		_ = os.Setenv("MUREKA_API_KEY", builtinAPIKey)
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

func buildSummary(filePath string, in prompt.Inputs, built prompt.Built, lyricsMode, userLyrics string, c *mureka.Client, model string, n int) string {
	var b strings.Builder
	fi, _ := os.Stat(filePath)
	fmt.Fprintf(&b, "file: %s\n", filePath)
	if fi != nil {
		fmt.Fprintf(&b, "fileBytes: %d\n", fi.Size())
	}
	fmt.Fprintf(&b, "murekaBaseURL: %s\n", c.BaseURL)
	fmt.Fprintf(&b, "styleLabel: %s\n", in.StyleLabel)
	if built.Style.ID != "" {
		fmt.Fprintf(&b, "styleId: %s\n", built.Style.ID)
	}
	fmt.Fprintf(&b, "stylePrompt(murekaPrompt): %s\n", built.Style.MurekaPrompt)
	if strings.TrimSpace(model) == "" {
		model = "auto"
	}
	fmt.Fprintf(&b, "model: %s\n", model)
	if n <= 0 {
		n = 1
	}
	fmt.Fprintf(&b, "n: %d\n", n)
	fmt.Fprintf(&b, "songVocalField: %s\n", c.SongGenerateVocalFieldName)
	fmt.Fprintf(&b, "promptFinal: %s\n", built.PromptFinal)
	fmt.Fprintf(&b, "lyricsMode: %s\n", lyricsMode)
	if lyricsMode == "User" {
		fmt.Fprintf(&b, "userLyricsPreview: %s\n", preview(userLyrics, 180))
	}
	return b.String()
}

func preview(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", "\\n")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

func validateVocalSample(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".m4a" && ext != ".mp3" {
		return fmt.Errorf("invalid file type %q (only .m4a/.mp3 supported for vocal sample)", ext)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("cannot stat file: %v", err)
	}
	// Mureka vocal clone doc: <10MB
	const maxBytes = 10 * 1024 * 1024
	if fi.Size() > maxBytes {
		return fmt.Errorf("file too large (%d bytes); vocal sample must be < 10MB", fi.Size())
	}
	return nil
}

// extractVocalID was used for /v1/vocal/clone. We currently use /v1/files/upload(purpose=voice),
// which returns a typed FilesUploadResponse with an ID field.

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

