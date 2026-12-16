package app

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"blonymonitorv2/db"

	"github.com/jmoiron/sqlx"
)

func TestOBSOverlaySettingsClampAndPersist(t *testing.T) {
	t.Setenv("MABI_WORK_DIR", t.TempDir())

	app := NewApp()
	if got := app.GetOBSOverlaySettings(); got.Enabled || got.MaxVisible != obsOverlayDefaultMax || got.LifetimeSec != obsOverlayDefaultLifetime || got.Layout != "vertical" || got.AlignX != "right" || got.AlignY != "bottom" || got.Running || got.URL != "" {
		t.Fatalf("default settings = %+v", got)
	}

	got, err := app.SetOBSOverlaySettings(OBSOverlaySettings{Enabled: false, MaxVisible: 0})
	if err != nil {
		t.Fatalf("save default max: %v", err)
	}
	if got.MaxVisible != obsOverlayDefaultMax || got.Enabled || got.Running {
		t.Fatalf("zero max settings = %+v", got)
	}

	got, err = app.SetOBSOverlaySettings(OBSOverlaySettings{Enabled: false, MaxVisible: 50})
	if err != nil {
		t.Fatalf("save capped max: %v", err)
	}
	if got.MaxVisible != obsOverlayMaxCap {
		t.Fatalf("capped max = %d", got.MaxVisible)
	}

	reloaded := newOBSOverlay()
	if reloaded.maxVisible != obsOverlayMaxCap || reloaded.savedEnabled {
		t.Fatalf("reloaded settings = enabled %v max %d", reloaded.savedEnabled, reloaded.maxVisible)
	}

	got, err = app.SetOBSOverlaySettings(OBSOverlaySettings{
		Enabled:    false,
		MaxVisible: 4,
		Layout:     "horizontal",
		AlignX:     "center",
		AlignY:     "top",
	})
	if err != nil {
		t.Fatalf("save placement: %v", err)
	}
	if got.Layout != "horizontal" || got.AlignX != "center" || got.AlignY != "top" || got.MaxVisible != 4 {
		t.Fatalf("placement settings = %+v", got)
	}

	got, err = app.SetOBSOverlaySettings(OBSOverlaySettings{Enabled: false, MaxVisible: 4, Layout: "diagonal", AlignX: "nope"})
	if err != nil {
		t.Fatalf("save invalid placement: %v", err)
	}
	if got.Layout != "vertical" || got.AlignX != "right" || got.AlignY != "bottom" {
		t.Fatalf("invalid placement was not normalized: %+v", got)
	}

	got, err = app.SetOBSOverlaySettings(OBSOverlaySettings{Enabled: false, MaxVisible: 4, LifetimeSec: 90})
	if err != nil {
		t.Fatalf("save lifetime: %v", err)
	}
	if got.LifetimeSec != obsOverlayMaxLifetime {
		t.Fatalf("lifetime was not capped: %+v", got)
	}
	if got, err = app.SetOBSOverlaySettings(OBSOverlaySettings{Enabled: false, MaxVisible: 4, LifetimeSec: 0}); err != nil || got.LifetimeSec != obsOverlayDefaultLifetime {
		t.Fatalf("unset lifetime = %+v, err %v", got, err)
	}

	placed := newOBSOverlay()
	if placed.layout != "vertical" || placed.alignX != "right" || placed.alignY != "bottom" || placed.maxVisible != 4 {
		t.Fatalf("reloaded placement = %s %s %s max %d", placed.layout, placed.alignX, placed.alignY, placed.maxVisible)
	}
}

func TestOBSOverlayPublishesCurrentCharacterSkills(t *testing.T) {
	t.Setenv("MABI_WORK_DIR", t.TempDir())

	testDB, err := sqlx.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	if _, err := testDB.Exec(`CREATE TABLE SkillInfo (
		SkillID INTEGER, SkillEngName TEXT, SkillLocalName TEXT, SkillDesc TEXT, ImageData TEXT
	)`); err != nil {
		t.Fatalf("create SkillInfo table: %v", err)
	}
	const skillIcon = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	if _, err := testDB.Exec(
		`INSERT INTO SkillInfo (SkillID, SkillEngName, SkillLocalName, SkillDesc, ImageData) VALUES (?, ?, ?, ?, ?)`,
		59167, "Smash", "暴击", "", skillIcon,
	); err != nil {
		t.Fatalf("insert skill: %v", err)
	}
	previousDB := db.DB
	db.DB = testDB
	t.Cleanup(func() {
		db.DB = previousDB
		_ = testDB.Close()
		skillNameCache.mu.Lock()
		delete(skillNameCache.items, 59167)
		skillNameCache.mu.Unlock()
	})

	app := NewApp()
	app.selfId = "42"
	settings, err := app.SetOBSOverlaySettings(OBSOverlaySettings{Enabled: true, MaxVisible: 6})
	if err != nil {
		t.Fatalf("enable overlay: %v", err)
	}
	defer app.obs.Load().stop()
	if !settings.Running || settings.URL == "" || settings.Error != "" {
		t.Fatalf("running settings = %+v", settings)
	}

	page, err := http.Get(settings.URL)
	if err != nil {
		t.Fatalf("get overlay page: %v", err)
	}
	pageBody, _ := io.ReadAll(page.Body)
	page.Body.Close()
	if page.StatusCode != http.StatusOK || !strings.Contains(string(pageBody), "idleMs: 10000") {
		t.Fatalf("overlay page status %d", page.StatusCode)
	}

	icon, err := http.Get(settings.URL + "icon/1")
	if err != nil {
		t.Fatalf("get icon: %v", err)
	}
	icon.Body.Close()
	if icon.StatusCode != http.StatusOK || icon.Header.Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("missing icon response = %d %s", icon.StatusCode, icon.Header.Get("Content-Type"))
	}
	knownIcon, err := http.Get(settings.URL + "icon/59167")
	if err != nil {
		t.Fatalf("get known icon: %v", err)
	}
	knownIcon.Body.Close()
	if knownIcon.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("skill icon content type = %s", knownIcon.Header.Get("Content-Type"))
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, settings.URL+"events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("open event stream: %v", err)
	}
	defer resp.Body.Close()

	received := make(chan string, 1)
	go func() {
		buf := make([]byte, 8192)
		var text strings.Builder
		for {
			n, readErr := resp.Body.Read(buf)
			if n > 0 {
				text.Write(buf[:n])
				if strings.Contains(text.String(), `"damage":321`) {
					received <- text.String()
					return
				}
			}
			if readErr != nil {
				received <- text.String()
				return
			}
		}
	}()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && app.obs.Load().clientN.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if app.obs.Load().clientN.Load() == 0 {
		t.Fatal("event stream did not connect")
	}

	skillNameCache.mu.Lock()
	delete(skillNameCache.items, 59167)
	skillNameCache.mu.Unlock()

	const skillID = 59167
	app.addDamage(42, 99, skillID, 321, true)
	app.addDamage(7, 99, skillID, 999, false)

	select {
	case body := <-received:
		if !strings.Contains(body, `"skillId":59167`) || !strings.Contains(body, `"crit":true`) || !strings.Contains(body, `"name":"暴击"`) {
			t.Fatalf("skill event = %s", body)
		}
		if strings.Contains(body, "999") {
			t.Fatalf("overlay included another character's damage: %s", body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the skill event")
	}

	config, err := http.Get(settings.URL + "config")
	if err != nil {
		t.Fatalf("get config: %v", err)
	}
	configBody, _ := io.ReadAll(config.Body)
	config.Body.Close()
	if !strings.Contains(string(configBody), `"maxVisible":6`) || !strings.Contains(string(configBody), `"idleMs":10000`) || !strings.Contains(string(configBody), `"layout":"vertical"`) || !strings.Contains(string(configBody), `"alignX":"right"`) || !strings.Contains(string(configBody), `"alignY":"bottom"`) {
		t.Fatalf("config = %s", configBody)
	}
}

func TestDisplayOBSSkillNameFallsBack(t *testing.T) {
	if got := displayOBSSkillName(0, "0"); got != "普通攻击" {
		t.Fatalf("basic attack name = %q", got)
	}
	if got := displayOBSSkillName(12, "12"); got != "技能 12" {
		t.Fatalf("unknown skill name = %q", got)
	}
	if got := displayOBSSkillName(12, "暴击"); got != "暴击" {
		t.Fatalf("known skill name = %q", got)
	}
}
