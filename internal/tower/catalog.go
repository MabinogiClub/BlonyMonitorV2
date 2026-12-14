package tower

// CardDef is one of the 102 Erinn Tower cards.
type CardDef struct {
	ID           int
	Name         string
	Grade        string
	GroupID      int
	Job          string
	Attr         string
	Bonus        int
	TimeReduceMS int
}

// FloorDef is the static modifier table for one tower floor.
// Rates are hundredths of a percent: 145 means 1.45%.
type FloorDef struct {
	Floor      int
	BaseRate   int
	BaseTimeMS int
	BufPoint   int
	Resist     string
	Penalty    int
	Weak       string
	WeakBonus  int
}

const (
	SlotAssault = "assault"
	SlotTactics = "tactics"
	SlotSupport = "support"

	posBonus       = 3
	posBonusFull   = 5
	groupPairBonus = 3
	groupFullBonus = 6
	jobPairBonus   = 2
	jobFullBonus   = 4
)

var (
	cardsByID  map[int]CardDef
	floorsByID map[int]FloorDef
	slotOrder  = []string{SlotAssault, SlotTactics, SlotSupport}
)

func init() {
	cardsByID = make(map[int]CardDef, len(cardCatalog))
	for _, card := range cardCatalog {
		cardsByID[card.ID] = card
	}
	floorsByID = make(map[int]FloorDef, len(floorCatalog))
	for _, floor := range floorCatalog {
		floorsByID[floor.Floor] = floor
	}
}

func CardByID(id int) (CardDef, bool) {
	card, ok := cardsByID[id]
	return card, ok
}

func FloorByNumber(floor int) (FloorDef, bool) {
	item, ok := floorsByID[floor]
	return item, ok
}

func AllCards() []CardDef {
	out := make([]CardDef, len(cardCatalog))
	copy(out, cardCatalog)
	return out
}

func GroupName(id int) string {
	return groupNames[id]
}

func SlotForJob(job string) string {
	switch job {
	case "melee":
		return SlotAssault
	case "mage", "alchemist":
		return SlotTactics
	case "archer", "healer":
		return SlotSupport
	default:
		return ""
	}
}

func GradeLabel(grade string) string {
	switch grade {
	case "master":
		return "大师"
	case "epic":
		return "史诗"
	case "rare":
		return "精良"
	case "normal":
		return "普通"
	default:
		return grade
	}
}

func JobLabel(job string) string {
	switch job {
	case "melee":
		return "近战"
	case "archer":
		return "远距离"
	case "mage":
		return "魔法"
	case "healer":
		return "恢复"
	case "alchemist":
		return "炼金术士"
	default:
		return job
	}
}

func AttrLabel(attr string) string {
	switch attr {
	case "fire":
		return "火"
	case "ice":
		return "冰"
	case "lightning":
		return "雷"
	default:
		return attr
	}
}

func SlotLabel(slot string) string {
	switch slot {
	case SlotAssault:
		return "突击"
	case SlotTactics:
		return "战术"
	case SlotSupport:
		return "支援"
	default:
		return slot
	}
}

// TirednessPercent is the share of a card's win-rate bonus that remains.
// 0 shields used = 100, then 85 / 70 / 50 as the shared shield pool drops.
func TirednessPercent(level int) int {
	switch {
	case level <= 0:
		return 100
	case level == 1:
		return 85
	case level == 2:
		return 70
	default:
		return 50
	}
}

func Shields(level int) int {
	if level <= 0 {
		return 3
	}
	if level >= 3 {
		return 0
	}
	return 3 - level
}

func nextChallengeFloor(highestCleared int) int {
	if highestCleared >= 100 {
		return 100
	}
	if highestCleared < 0 {
		return 1
	}
	return highestCleared + 1
}
