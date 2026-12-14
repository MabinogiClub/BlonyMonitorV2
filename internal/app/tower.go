package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"blonymonitorv2/internal/packet"
	"blonymonitorv2/internal/tower"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type towerFile struct {
	Cards          []tower.OwnedCard `json:"cards"`
	HighestCleared int               `json:"highestCleared"`
	CurrentFloor   int               `json:"currentFloor"`
	Challenges     int               `json:"challenges"`
	Remaining      *int              `json:"remaining"`
	Team           []int             `json:"team"`
	HasTeam        bool              `json:"hasTeam"`
	Synced         bool              `json:"synced"`
	UpdatedAt      int64             `json:"updatedAt"`
}

func remainingOrUnknown(value *int) int {
	if value == nil {
		return -1
	}
	return *value
}

func towerStatePath() string {
	return filepath.Join(userDataDirectory(), "tower-event.json")
}

func (a *App) loadTowerState() {
	data, err := os.ReadFile(towerStatePath())
	if err != nil {
		return
	}
	var file towerFile
	if err := json.Unmarshal(data, &file); err != nil {
		logger.Printf("[Tower] 读取卡牌记录失败: %v", err)
		return
	}
	state := tower.State{
		Cards:          make(map[int]tower.OwnedCard, len(file.Cards)),
		HighestCleared: file.HighestCleared,
		CurrentFloor:   file.CurrentFloor,
		Challenges:     file.Challenges,
		Remaining:      remainingOrUnknown(file.Remaining),
		HasTeam:        file.HasTeam,
		Synced:         file.Synced,
		UpdatedAt:      file.UpdatedAt,
	}
	for _, card := range file.Cards {
		if card.ID < 1 || card.Count <= 0 {
			continue
		}
		state.Cards[card.ID] = card
	}
	if file.HasTeam && len(file.Team) == 3 {
		state.Team = [3]int{file.Team[0], file.Team[1], file.Team[2]}
	}
	a.towerMu.Lock()
	a.tower = state
	a.towerMu.Unlock()
}

func (a *App) saveTowerState() {
	a.towerMu.Lock()
	snap := a.tower.Clone()
	a.towerMu.Unlock()

	cards := make([]tower.OwnedCard, 0, len(snap.Cards))
	for _, card := range snap.Cards {
		if card.Count > 0 {
			cards = append(cards, card)
		}
	}
	file := towerFile{
		Cards:          cards,
		HighestCleared: snap.HighestCleared,
		CurrentFloor:   snap.CurrentFloor,
		Challenges:     snap.Challenges,
		Remaining:      &snap.Remaining,
		HasTeam:        snap.HasTeam,
		Synced:         snap.Synced,
		UpdatedAt:      snap.UpdatedAt,
	}
	if snap.HasTeam {
		file.Team = []int{snap.Team[0], snap.Team[1], snap.Team[2]}
	}
	data, err := json.Marshal(file)
	if err != nil {
		return
	}
	path := towerStatePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
	}
}

func (a *App) handleTowerPacket(pkt *packet.GamePacket) {
	if pkt == nil {
		return
	}
	event, ok := tower.Decode(pkt.Op, pkt.Msg)
	if !ok {
		return
	}
	a.applyTowerEvent(pkt, event)
}

func (a *App) handleTowerStat(pkt *packet.GamePacket) {
	if pkt == nil {
		return
	}
	event, ok := tower.DecodeStat(pkt.Msg)
	if !ok {
		return
	}
	a.applyTowerEvent(pkt, event)
}

func (a *App) applyTowerEvent(pkt *packet.GamePacket, event tower.Event) {
	at := pkt.At.UnixMilli()
	if pkt.At.IsZero() {
		at = time.Now().UnixMilli()
	}
	a.towerMu.Lock()
	changed := a.tower.Apply(event, at)
	a.towerMu.Unlock()
	if !changed {
		return
	}
	a.saveTowerState()
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "tower-updated")
	}
}

// GetTowerState returns the saved card collection.
func (a *App) GetTowerState() tower.ViewState {
	a.towerMu.Lock()
	state := a.tower.Clone()
	a.towerMu.Unlock()
	return tower.BuildView(state)
}

// GetTowerRecommendation returns the highest win-rate expeditions for a floor.
// floor 0 uses the floor the account is currently challenging.
func (a *App) GetTowerRecommendation(floor int) tower.Recommendation {
	a.towerMu.Lock()
	state := a.tower.Clone()
	a.towerMu.Unlock()
	return tower.BuildRecommendation(state, floor)
}
