package app

import (
	"testing"
	"time"

	"blonymonitorv2/internal/packet"
)

func TestTowerSnapshotPersistsAndRecommends(t *testing.T) {
	t.Setenv("MABI_WORK_DIR", t.TempDir())
	app := NewApp()
	app.handleTowerPacket(&packet.GamePacket{
		At:  time.UnixMilli(1_700_000_000_000),
		Op:  opcodeTowerSnapshot,
		Msg: towerInts(3, 13, 1, 0, 34, 1, 1, 14, 1, 0, 0),
	})

	state := app.GetTowerState()
	if !state.Synced || state.OwnedSpecies != 3 {
		t.Fatalf("state synced=%v species=%d", state.Synced, state.OwnedSpecies)
	}
	recommendation := app.GetTowerRecommendation(19)
	if len(recommendation.Teams) == 0 || recommendation.Teams[0].WinRate != 5859 {
		t.Fatalf("recommendation = %+v", recommendation.Teams)
	}

	reloaded := NewApp()
	reloaded.loadTowerState()
	again := reloaded.GetTowerState()
	if !again.Synced || again.OwnedSpecies != 3 {
		t.Fatalf("reloaded species = %d synced=%v", again.OwnedSpecies, again.Synced)
	}
}

func towerInts(values ...int) packet.Message {
	msg := make(packet.Message, 0, len(values))
	for i, value := range values {
		if i == 0 {
			msg = append(msg, packet.NewMessageElemByte(uint8(value)))
			continue
		}
		msg = append(msg, packet.NewMessageElemInt(uint32(value)))
	}
	return msg
}
