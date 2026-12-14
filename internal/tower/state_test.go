package tower

import (
	"testing"

	"blonymonitorv2/internal/packet"
)

func TestSnapshotSetsCollectionAndNextFloor(t *testing.T) {
	values := []int{
		2,
		13, 1, 0,
		34, 1, 1,
		1,
		17, 5479, 6, 18, 20, 24,
		1, 1, 17, 40, 17, 2, 102, 9,
	}
	event, ok := Decode(OpSnapshot, intsMessage(values))
	if !ok || !event.Snapshot {
		t.Fatal("snapshot was not decoded")
	}
	var state State
	state.Apply(event, 10)
	if !state.Synced || state.HighestCleared != 17 || state.CurrentFloor != 18 {
		t.Fatalf("state = %+v", state)
	}
	if state.Challenges != 40 {
		t.Fatalf("challenges = %d", state.Challenges)
	}
	if state.Cards[34].Tiredness != 1 || state.Cards[13].Count != 1 {
		t.Fatalf("cards = %+v", state.Cards)
	}
}

func TestProgressKeepsSeasonChallengeTotal(t *testing.T) {
	event, ok := Decode(OpProgress, intsMessage([]int{0, 1, 1, 18, 41, 18, 69, 102, 51}))
	if !ok || event.HasRemaining || event.Challenges != 41 {
		t.Fatalf("event = %+v ok=%v", event, ok)
	}
}

func TestStatMovesFloorAndRemaining(t *testing.T) {
	remaining, ok := DecodeStat(packet.Message{
		packet.NewMessageElemString("METERTC"),
		packet.NewMessageElemInt(7),
	})
	if !ok || !remaining.HasRemaining || remaining.Remaining != 7 {
		t.Fatalf("remaining = %+v ok=%v", remaining, ok)
	}
	cleared, ok := DecodeStat(packet.Message{
		packet.NewMessageElemString("METEF"),
		packet.NewMessageElemInt(21),
	})
	if !ok || !cleared.FloorForce || cleared.Floor != 21 {
		t.Fatalf("floor = %+v ok=%v", cleared, ok)
	}
	state := State{HighestCleared: 19, CurrentFloor: 20, Remaining: -1}
	state.Apply(remaining, 1)
	fought, ok := Decode(OpTeam, intsMessage([]int{0, 3, 65, 2, 1, 20, 1, 1, 21, 1, 0, 20, 4270, 2, 65, 20, 21, 1, 20, 44, 20, 69, 102, 51}))
	if !ok {
		t.Fatal("team packet was not decoded")
	}
	state.Apply(fought, 2)
	state.Apply(cleared, 3)
	state.Apply(fought, 4)
	if state.CurrentFloor != 21 || state.HighestCleared != 20 || state.Remaining != 7 {
		t.Fatalf("state floor=%d cleared=%d remaining=%d", state.CurrentFloor, state.HighestCleared, state.Remaining)
	}
	spent, ok := DecodeStat(packet.Message{
		packet.NewMessageElemString("METERTC"),
		packet.NewMessageElemInt(6),
	})
	if !ok {
		t.Fatal("spent stat was not decoded")
	}
	state.Apply(spent, 5)
	if state.Remaining != 6 || state.CurrentFloor != 21 {
		t.Fatalf("after spend floor=%d remaining=%d", state.CurrentFloor, state.Remaining)
	}
}

func TestGachaUpdatesCounts(t *testing.T) {
	event, ok := Decode(OpGacha, intsMessage([]int{1, 1, 98, -1, 1, 98, 2, 0}))
	if !ok {
		t.Fatal("gacha was not decoded")
	}
	state := State{Cards: map[int]OwnedCard{98: {ID: 98, Count: 1}}}
	state.Apply(event, 20)
	if state.Cards[98].Count != 2 || state.Cards[98].Tiredness != 0 {
		t.Fatalf("card = %+v", state.Cards[98])
	}
}

func TestTeamPacketUpdatesFloorAndStamina(t *testing.T) {
	values := []int{0, 3, 13, 1, 2, 14, 1, 2, 34, 1, 3, 19, 5379, 3, 13, 34, 14, 1, 19, 42, 19, 69, 102, 51}
	event, ok := Decode(OpTeam, intsMessage(values))
	if !ok || event.Floor != 19 || event.Team == nil {
		t.Fatalf("event = %+v ok=%v", event, ok)
	}
	if event.Team[0] != 13 || event.Team[1] != 34 || event.Team[2] != 14 {
		t.Fatalf("team = %v", event.Team)
	}
	state := State{Cards: map[int]OwnedCard{}, HighestCleared: 18, CurrentFloor: 19}
	state.Apply(event, 30)
	if state.Cards[34].Tiredness != 3 || state.Challenges != 42 || !state.HasTeam {
		t.Fatalf("state = %+v", state)
	}
}

func intsMessage(values []int) packet.Message {
	msg := make(packet.Message, 0, len(values))
	for _, value := range values {
		if value < 0 {
			msg = append(msg, packet.NewMessageElemInt(0xFFFFFFFF))
			continue
		}
		if value <= 255 && len(msg) == 0 {
			msg = append(msg, packet.NewMessageElemByte(uint8(value)))
			continue
		}
		msg = append(msg, packet.NewMessageElemInt(uint32(value)))
	}
	return msg
}
