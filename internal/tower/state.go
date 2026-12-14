package tower

import "blonymonitorv2/internal/packet"

const (
	OpSnapshot  = 0x39c9c
	OpProgress  = 0x39ca0
	OpTeam      = 0x39ca1
	OpSynthesis = 0x39ca5
	OpGacha     = 0x39ca7
)

// State is the account's live tower collection.
type State struct {
	Cards          map[int]OwnedCard
	HighestCleared int
	CurrentFloor   int
	Challenges     int
	Team           [3]int
	HasTeam        bool
	// Remaining is the daily challenges still left, shown as the numerator of 6/10.
	// -1 means the stat has not arrived yet.
	Remaining int
	Synced    bool
	UpdatedAt int64
}

func (s State) Clone() State {
	next := s
	next.Cards = make(map[int]OwnedCard, len(s.Cards))
	for id, card := range s.Cards {
		next.Cards[id] = card
	}
	return next
}

func (s *State) ownedSlice() []OwnedCard {
	out := make([]OwnedCard, 0, len(s.Cards))
	for _, card := range s.Cards {
		if card.Count > 0 {
			out = append(out, card)
		}
	}
	return out
}

// Event is one decoded tower packet.
type Event struct {
	Snapshot     bool
	Cards        []OwnedCard
	Highest      int
	Challenges   int
	Floor        int
	Team         *[3]int
	FloorForce   bool
	Remaining    int
	HasRemaining bool
}

func (s *State) Apply(event Event, at int64) bool {
	if s.Cards == nil {
		s.Cards = map[int]OwnedCard{}
	}
	changed := false
	if event.Snapshot {
		next := make(map[int]OwnedCard, len(event.Cards))
		for _, card := range event.Cards {
			if card.Count > 0 {
				next[card.ID] = card
			}
		}
		s.Cards = next
		s.HighestCleared = event.Highest
		s.CurrentFloor = nextChallengeFloor(event.Highest)
		if event.Challenges >= 0 {
			s.Challenges = event.Challenges
		}
		if event.HasRemaining {
			s.Remaining = event.Remaining
		}
		s.HasTeam = false
		s.Team = [3]int{}
		s.Synced = true
		changed = true
	}
	if !event.Snapshot && len(event.Cards) > 0 {
		for _, card := range event.Cards {
			if card.Count <= 0 {
				delete(s.Cards, card.ID)
				continue
			}
			s.Cards[card.ID] = card
		}
		s.Synced = true
		changed = true
	}
	if event.Floor >= 1 && event.Floor <= 100 {
		if event.Floor-1 > s.HighestCleared {
			s.HighestCleared = event.Floor - 1
		}
		// A finished attempt reports the floor that was fought. The live floor
		// stat (METEF) is the one that moves the page forward after a clear.
		if event.FloorForce || event.Floor >= s.CurrentFloor {
			s.CurrentFloor = event.Floor
		}
		changed = true
	}
	if event.Team != nil {
		s.Team = *event.Team
		s.HasTeam = true
		changed = true
	}
	if event.Challenges >= 0 && !event.Snapshot {
		s.Challenges = event.Challenges
		changed = true
	}
	if event.HasRemaining && !event.Snapshot {
		s.Remaining = event.Remaining
		changed = true
	}
	if changed {
		s.UpdatedAt = at
	}
	return changed
}

// Decode reads a tower packet. The bool is false when the opcode is unrelated
// or the payload does not match a known shape.
func Decode(op uint32, msg packet.Message) (Event, bool) {
	switch op {
	case OpSnapshot, OpProgress, OpTeam, OpSynthesis, OpGacha:
	default:
		return Event{}, false
	}
	values, ok := messageInts(msg)
	if !ok {
		return Event{}, false
	}
	switch op {
	case OpSnapshot:
		event, ok := decodeSnapshot(values)
		return event, ok
	case OpGacha:
		event, ok := decodeGacha(values)
		return event, ok
	case OpSynthesis:
		event, ok := decodeSynthesis(values)
		return event, ok
	case OpTeam:
		event, ok := decodeTeam(values)
		return event, ok
	case OpProgress:
		challenges, ok := challengesFromTail(values)
		if !ok {
			return Event{}, false
		}
		return Event{Challenges: challenges}, true
	default:
		return Event{}, false
	}
}

func messageInts(msg packet.Message) ([]int, bool) {
	if len(msg) == 0 {
		return nil, false
	}
	values := make([]int, 0, len(msg))
	for _, elem := range msg {
		switch elem.Type() {
		case packet.MessageElemTypeByte:
			values = append(values, int(elem.Data().(uint8)))
		case packet.MessageElemTypeShort:
			values = append(values, int(elem.Data().(uint16)))
		case packet.MessageElemTypeInt:
			value := elem.Data().(uint32)
			if value == 0xFFFFFFFF {
				values = append(values, -1)
				continue
			}
			values = append(values, int(value))
		default:
			return nil, false
		}
	}
	return values, true
}

func decodeSnapshot(values []int) (Event, bool) {
	if len(values) < 1 {
		return Event{}, false
	}
	count := values[0]
	if count < 0 || count > 102 || len(values) < 1+count*3 {
		return Event{}, false
	}
	cards, ok := readTriples(values[1:1+count*3], count)
	if !ok {
		return Event{}, false
	}
	rest := values[1+count*3:]
	highest := 0
	if len(rest) > 0 {
		records := rest[0]
		if records < 0 || records > 100 || len(rest) < 1+records*6 {
			return Event{}, false
		}
		for i := 0; i < records; i++ {
			floor := rest[1+i*6]
			if floor < 1 || floor > 100 {
				return Event{}, false
			}
			if floor > highest {
				highest = floor
			}
		}
		rest = rest[1+records*6:]
	}
	event := Event{Snapshot: true, Cards: cards, Highest: highest, Challenges: -1}
	if challenges, ok := challengesFromTail(rest); ok {
		event.Challenges = challenges
	}
	return event, true
}

func decodeGacha(values []int) (Event, bool) {
	if len(values) < 4 {
		return Event{}, false
	}
	drawCount := values[1]
	if drawCount < 1 || drawCount > 10 || len(values) < 3+drawCount {
		return Event{}, false
	}
	if values[2+drawCount] != -1 {
		return Event{}, false
	}
	updateCount := values[3+drawCount]
	cards, ok := triplesAt(values, 4+drawCount, updateCount)
	if !ok {
		return Event{}, false
	}
	return Event{Cards: cards, Challenges: -1}, true
}

func decodeSynthesis(values []int) (Event, bool) {
	if len(values) < 3 {
		return Event{}, false
	}
	if values[1] < 1 || values[1] > 102 {
		return Event{}, false
	}
	updateCount := values[2]
	cards, ok := triplesAt(values, 3, updateCount)
	if !ok || len(cards) == 0 {
		return Event{}, false
	}
	event := Event{Cards: cards, Challenges: -1}
	if challenges, ok := challengesFromTail(values[3+updateCount*3:]); ok {
		event.Challenges = challenges
	}
	return event, true
}

func decodeTeam(values []int) (Event, bool) {
	if len(values) < 2 {
		return Event{}, false
	}
	count := values[1]
	cards, ok := triplesAt(values, 2, count)
	if !ok || len(cards) == 0 {
		return Event{}, false
	}
	event := Event{Cards: cards, Challenges: -1}
	rest := values[2+count*3:]
	if len(rest) >= 2 && rest[0] >= 1 && rest[0] <= 100 && rest[1] >= 0 && rest[1] <= 20000 {
		event.Floor = rest[0]
		if len(rest) >= 6 && rest[2] == 3 {
			team := [3]int{rest[3], rest[4], rest[5]}
			if validTeam(team) {
				event.Team = &team
			}
		}
	}
	if challenges, ok := challengesFromTail(rest); ok {
		event.Challenges = challenges
	}
	return event, true
}

func triplesAt(values []int, offset, count int) ([]OwnedCard, bool) {
	if count < 0 || count > 102 || len(values) < offset+count*3 {
		return nil, false
	}
	return readTriples(values[offset:offset+count*3], count)
}

func readTriples(values []int, count int) ([]OwnedCard, bool) {
	if len(values) != count*3 {
		return nil, false
	}
	cards := make([]OwnedCard, 0, count)
	for i := 0; i < count; i++ {
		card := OwnedCard{ID: values[i*3], Count: values[i*3+1], Tiredness: values[i*3+2]}
		if card.ID < 1 || card.ID > 102 || card.Count < 0 || card.Count > 999 || card.Tiredness < 0 || card.Tiredness > 3 {
			return nil, false
		}
		cards = append(cards, card)
	}
	return cards, true
}

func validTeam(team [3]int) bool {
	seen := map[int]bool{}
	for _, id := range team {
		if id < 1 || id > 102 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// DecodeStat reads one character stat. METEF is the floor the client is on
// after a clear, and METERTC is the remaining daily challenges.
func DecodeStat(msg packet.Message) (Event, bool) {
	key := ""
	for _, elem := range msg {
		switch elem.Type() {
		case packet.MessageElemTypeString:
			name, _ := elem.Data().(string)
			if len(name) >= 4 && name[:4] == "METE" {
				key = name
			}
		case packet.MessageElemTypeInt:
			if key == "" {
				continue
			}
			value := int(elem.Data().(uint32))
			event := Event{Challenges: -1}
			switch key {
			case "METEF", "METEBFL":
				if value < 1 || value > 100 {
					return Event{}, false
				}
				event.Floor = value
				event.FloorForce = key == "METEF"
			case "METERTC":
				if value < 0 || value > 20 {
					return Event{}, false
				}
				event.Remaining = value
				event.HasRemaining = true
			default:
				return Event{}, false
			}
			return event, true
		}
	}
	return Event{}, false
}

func hasProgressTail(values []int) bool {
	return len(values) >= 6 && values[len(values)-2] == 102
}

// challengesFromTail reads the progress suffix
// [floor, challenges, floor, species, 102, extra].
func challengesFromTail(values []int) (int, bool) {
	if !hasProgressTail(values) {
		return 0, false
	}
	floor := values[len(values)-6]
	again := values[len(values)-4]
	challenges := values[len(values)-5]
	species := values[len(values)-3]
	if floor < 0 || floor > 100 || again < 0 || again > 100 || challenges < 0 || challenges > 100000 {
		return 0, false
	}
	if species < 0 || species > 102 {
		return 0, false
	}
	return challenges, true
}
