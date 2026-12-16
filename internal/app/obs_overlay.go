package app

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"blonymonitorv2/db"
)

//go:embed obs_overlay_page.html
var obsOverlayPage embed.FS

const (
	obsOverlaySettingsFile    = "blonymonitor-obs-overlay.json"
	obsOverlayPort            = 17621
	obsOverlayPortTries       = 20
	obsOverlayDefaultMax      = 6
	obsOverlayMaxCap          = 20
	obsOverlayDefaultLifetime = 10
	obsOverlayMinLifetime     = 1
	obsOverlayMaxLifetime     = 60
	obsOverlayMergeMS         = 600
)

// OBSOverlaySettings is the OBS browser-source skill queue.
type OBSOverlaySettings struct {
	Enabled     bool   `json:"enabled"`
	MaxVisible  int    `json:"maxVisible"`
	Layout      string `json:"layout"`
	AlignX      string `json:"alignX"`
	AlignY      string `json:"alignY"`
	LifetimeSec int    `json:"lifetimeSec"`
	URL         string `json:"url"`
	Running     bool   `json:"running"`
	Error       string `json:"error"`
}

type obsOverlayFile struct {
	Enabled     bool   `json:"enabled"`
	MaxVisible  int    `json:"maxVisible"`
	Layout      string `json:"layout"`
	AlignX      string `json:"alignX"`
	AlignY      string `json:"alignY"`
	LifetimeSec int    `json:"lifetimeSec"`
}

type obsSkillEvent struct {
	SkillID int     `json:"skillId"`
	Name    string  `json:"name"`
	Damage  float64 `json:"damage"`
	Crit    bool    `json:"crit"`
	Seq     int64   `json:"seq"`
}

type obsConfigPayload struct {
	MaxVisible int    `json:"maxVisible"`
	IdleMS     int    `json:"idleMs"`
	MergeMS    int    `json:"mergeMs"`
	Layout     string `json:"layout"`
	AlignX     string `json:"alignX"`
	AlignY     string `json:"alignY"`
}

type obsIconEntry struct {
	data []byte
	png  bool
}

type obsOverlay struct {
	mu           sync.Mutex
	savedEnabled bool
	maxVisible   int
	layout       string
	alignX       string
	alignY       string
	lifetimeSec  int
	errText      string
	url          string
	ln           net.Listener
	srv          *http.Server
	subs         map[chan []byte]struct{}
	running      atomic.Bool
	clientN      atomic.Int32
	icons        sync.Map
}

func obsOverlaySettingsPath() string {
	return filepath.Join(userDataDirectory(), obsOverlaySettingsFile)
}

func normalizeOBSMax(n int) int {
	if n < 1 {
		return obsOverlayDefaultMax
	}
	if n > obsOverlayMaxCap {
		return obsOverlayMaxCap
	}
	return n
}

func normalizeOBSLayout(layout string) string {
	if layout == "horizontal" {
		return layout
	}
	return "vertical"
}

func normalizeOBSAlignX(align string) string {
	switch align {
	case "left", "center", "right":
		return align
	default:
		return "right"
	}
}

func normalizeOBSAlignY(align string) string {
	switch align {
	case "top", "center", "bottom":
		return align
	default:
		return "bottom"
	}
}

func normalizeOBSLifetime(seconds int) int {
	if seconds < obsOverlayMinLifetime {
		return obsOverlayDefaultLifetime
	}
	if seconds > obsOverlayMaxLifetime {
		return obsOverlayMaxLifetime
	}
	return seconds
}

func displayOBSSkillName(skillID int, name string) string {
	if name == "" || name == strconv.Itoa(skillID) {
		if skillID == 0 {
			return "普通攻击"
		}
		return "技能 " + strconv.Itoa(skillID)
	}
	return name
}

func loadOBSOverlayFile() obsOverlayFile {
	fallback := obsOverlayFile{
		MaxVisible:  obsOverlayDefaultMax,
		Layout:      normalizeOBSLayout(""),
		AlignX:      normalizeOBSAlignX(""),
		AlignY:      normalizeOBSAlignY(""),
		LifetimeSec: normalizeOBSLifetime(0),
	}
	data, err := os.ReadFile(obsOverlaySettingsPath())
	if err != nil {
		return fallback
	}
	var file obsOverlayFile
	if json.Unmarshal(data, &file) != nil {
		return fallback
	}
	file.MaxVisible = normalizeOBSMax(file.MaxVisible)
	file.Layout = normalizeOBSLayout(file.Layout)
	file.AlignX = normalizeOBSAlignX(file.AlignX)
	file.AlignY = normalizeOBSAlignY(file.AlignY)
	file.LifetimeSec = normalizeOBSLifetime(file.LifetimeSec)
	return file
}

func newOBSOverlay() *obsOverlay {
	file := loadOBSOverlayFile()
	return &obsOverlay{
		savedEnabled: file.Enabled,
		maxVisible:   file.MaxVisible,
		layout:       file.Layout,
		alignX:       file.AlignX,
		alignY:       file.AlignY,
		lifetimeSec:  file.LifetimeSec,
		subs:         make(map[chan []byte]struct{}),
	}
}

func (a *App) obsOverlay() *obsOverlay {
	if overlay := a.obs.Load(); overlay != nil {
		return overlay
	}
	a.obsOnce.Do(func() {
		a.obs.Store(newOBSOverlay())
	})
	return a.obs.Load()
}

func (a *App) obsHasViewers() bool {
	overlay := a.obs.Load()
	return overlay != nil && overlay.running.Load() && overlay.clientN.Load() > 0
}

func (a *App) publishOBSSkill(hit *obsSkillEvent) {
	if hit == nil {
		return
	}
	overlay := a.obs.Load()
	if overlay == nil {
		return
	}
	overlay.broadcast("hit", hit)
}

func (a *App) clearOBSOverlay() {
	overlay := a.obs.Load()
	if overlay == nil {
		return
	}
	overlay.broadcast("clear", struct{}{})
}

// GetOBSOverlaySettings returns the OBS skill queue switch, limit, and local URL.
func (a *App) GetOBSOverlaySettings() OBSOverlaySettings {
	return a.obsOverlay().snapshot()
}

// SetOBSOverlaySettings saves the switch and queue length, and starts or stops the local page.
func (a *App) SetOBSOverlaySettings(in OBSOverlaySettings) (OBSOverlaySettings, error) {
	overlay := a.obsOverlay()
	maxVisible := normalizeOBSMax(in.MaxVisible)
	overlay.mu.Lock()
	overlay.savedEnabled = in.Enabled
	overlay.maxVisible = maxVisible
	overlay.layout = normalizeOBSLayout(in.Layout)
	overlay.alignX = normalizeOBSAlignX(in.AlignX)
	overlay.alignY = normalizeOBSAlignY(in.AlignY)
	overlay.lifetimeSec = normalizeOBSLifetime(in.LifetimeSec)
	overlay.mu.Unlock()
	if err := overlay.save(); err != nil {
		return overlay.snapshot(), err
	}
	if in.Enabled {
		if err := overlay.start(); err != nil {
			logger.Printf("[OBS] 启动技能队列页面失败: %v", err)
		} else {
			overlay.broadcast("config", overlay.config())
		}
	} else {
		overlay.stop()
	}
	return overlay.snapshot(), nil
}

func (o *obsOverlay) save() error {
	o.mu.Lock()
	payload := obsOverlayFile{
		Enabled:     o.savedEnabled,
		MaxVisible:  o.maxVisible,
		Layout:      o.layout,
		AlignX:      o.alignX,
		AlignY:      o.alignY,
		LifetimeSec: o.lifetimeSec,
	}
	o.mu.Unlock()
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(userDataDirectory(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(obsOverlaySettingsPath(), data, 0o644)
}

func (o *obsOverlay) snapshot() OBSOverlaySettings {
	o.mu.Lock()
	defer o.mu.Unlock()
	url := ""
	if o.running.Load() {
		url = o.url
	}
	return OBSOverlaySettings{
		Enabled:     o.savedEnabled,
		MaxVisible:  o.maxVisible,
		Layout:      o.layout,
		AlignX:      o.alignX,
		AlignY:      o.alignY,
		LifetimeSec: o.lifetimeSec,
		URL:         url,
		Running:     o.running.Load(),
		Error:       o.errText,
	}
}

func (o *obsOverlay) config() obsConfigPayload {
	o.mu.Lock()
	defer o.mu.Unlock()
	return obsConfigPayload{
		MaxVisible: o.maxVisible,
		IdleMS:     o.lifetimeSec * 1000,
		MergeMS:    obsOverlayMergeMS,
		Layout:     o.layout,
		AlignX:     o.alignX,
		AlignY:     o.alignY,
	}
}

func (o *obsOverlay) wantEnabled() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.savedEnabled
}

func (o *obsOverlay) start() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.srv != nil {
		o.errText = ""
		return nil
	}
	ln, port, err := listenOBS()
	if err != nil {
		o.errText = "本地页面启动失败：" + err.Error()
		o.running.Store(false)
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/events", o.handleEvents)
	mux.HandleFunc("/icon/", o.handleIcon)
	mux.HandleFunc("/config", o.handleConfig)
	mux.HandleFunc("/", o.handleIndex)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	o.ln = ln
	o.srv = srv
	o.url = fmt.Sprintf("http://127.0.0.1:%d/", port)
	o.errText = ""
	o.running.Store(true)
	go func() {
		serveErr := srv.Serve(ln)
		if serveErr != nil && serveErr != http.ErrServerClosed {
			logger.Printf("[OBS] 技能队列页面已退出: %v", serveErr)
		}
	}()
	logger.Printf("[OBS] 技能队列页面已启动: %s", o.url)
	return nil
}

func (o *obsOverlay) stop() {
	o.mu.Lock()
	srv := o.srv
	o.srv = nil
	o.ln = nil
	o.url = ""
	o.errText = ""
	o.running.Store(false)
	o.mu.Unlock()
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func listenOBS() (net.Listener, int, error) {
	var last error
	for port := obsOverlayPort; port < obsOverlayPort+obsOverlayPortTries; port++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return ln, port, nil
		}
		last = err
	}
	if last == nil {
		last = fmt.Errorf("no local port available")
	}
	return nil, 0, last
}

func (o *obsOverlay) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	page, err := obsOverlayPage.ReadFile("obs_overlay_page.html")
	if err != nil {
		http.Error(w, "overlay page missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(page)
}

func (o *obsOverlay) handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(o.config())
}

func (o *obsOverlay) handleIcon(w http.ResponseWriter, r *http.Request) {
	idText := strings.TrimPrefix(r.URL.Path, "/icon/")
	skillID, err := strconv.Atoi(idText)
	if err != nil || skillID < 0 || strings.Contains(idText, "/") {
		http.NotFound(w, r)
		return
	}
	data, contentType := o.skillIcon(skillID)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func (o *obsOverlay) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan []byte, 256)
	o.mu.Lock()
	if o.subs == nil {
		o.subs = make(map[chan []byte]struct{})
	}
	o.subs[ch] = struct{}{}
	o.clientN.Add(1)
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		delete(o.subs, ch)
		o.clientN.Add(-1)
		o.mu.Unlock()
	}()

	if err := writeSSE(w, "config", o.config()); err != nil {
		return
	}
	flusher.Flush()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case frame, open := <-ch:
			if !open {
				return
			}
			if _, err := w.Write(frame); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (o *obsOverlay) broadcast(event string, payload any) {
	if o.clientN.Load() == 0 {
		return
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	frame := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, data))
	o.mu.Lock()
	defer o.mu.Unlock()
	for ch := range o.subs {
		select {
		case ch <- frame:
		default:
		}
	}
}

func writeSSE(w http.ResponseWriter, event string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	return err
}

func (o *obsOverlay) skillIcon(skillID int) ([]byte, string) {
	if cached, ok := o.icons.Load(skillID); ok {
		entry := cached.(obsIconEntry)
		if entry.png {
			return entry.data, "image/png"
		}
		return obsFallbackIcon, "image/svg+xml"
	}
	png := loadSkillIconPNG(skillID)
	o.icons.Store(skillID, obsIconEntry{data: png, png: len(png) > 0})
	if len(png) > 0 {
		return png, "image/png"
	}
	return obsFallbackIcon, "image/svg+xml"
}

func loadSkillIconPNG(skillID int) []byte {
	if db.DB == nil || skillID < 0 {
		return nil
	}
	var imageData string
	if err := db.DB.Get(&imageData, "SELECT ImageData FROM SkillInfo WHERE SkillID = ? LIMIT 1", skillID); err != nil {
		return nil
	}
	imageData = strings.TrimSpace(imageData)
	if comma := strings.Index(imageData, ","); strings.HasPrefix(imageData, "data:") && comma >= 0 {
		imageData = imageData[comma+1:]
	}
	imageData = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, imageData)
	if imageData == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(imageData)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(imageData)
		if err != nil {
			return nil
		}
	}
	return raw
}

var obsFallbackIcon = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#141a2e"/><path d="M32 8l6 18 18 6-18 6-6 18-6-18-18-6 18-6z" fill="#8af3ff"/></svg>`)
