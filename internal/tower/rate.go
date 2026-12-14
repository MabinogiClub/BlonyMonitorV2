package tower

// Placement is one card assigned to an expedition slot.
type Placement struct {
	Card      CardDef
	Tiredness int
	Slot      string
}

// Breakdown is a win-rate result in hundredths of a percent.
type Breakdown struct {
	Total        int
	Base         int
	Cards        int
	Group        int
	Job          int
	Weak         int
	Resist       int
	Position     int
	PositionFull int
	TimeReduceMS int
	BaseTimeMS   int
}

// OwnedCard is one card the account currently holds.
// Tiredness is the shared shield debt: 0 is full, 3 is empty.
type OwnedCard struct {
	ID        int
	Count     int
	Tiredness int
}

// Team is three distinct cards placed into 突击 / 战术 / 支援.
type Team struct {
	Placements [3]Placement
	Breakdown  Breakdown
}

// Rate applies the client formula checked against floor 17 (54.79%) and floor 19 (58.59%).
func Rate(floor FloorDef, placed []Placement) Breakdown {
	result := Breakdown{Base: floor.BaseRate, BaseTimeMS: floor.BaseTimeMS}
	groupCount := map[int]int{}
	jobCount := map[string]int{}
	matched := 0
	for _, place := range placed {
		result.Cards += place.Card.Bonus * TirednessPercent(place.Tiredness)
		result.TimeReduceMS += place.Card.TimeReduceMS
		groupCount[place.Card.GroupID]++
		if place.Card.Job != "" {
			jobCount[place.Card.Job]++
		}
		if floor.Weak != "" && place.Card.Attr == floor.Weak {
			result.Weak += floor.WeakBonus
		}
		if floor.Resist != "" && place.Card.Attr == floor.Resist {
			result.Resist += floor.Penalty
		}
		if SlotForJob(place.Card.Job) == place.Slot {
			matched++
		}
	}
	result.Position = matched * posBonus * 100
	if len(placed) == 3 && matched == 3 {
		result.PositionFull = posBonusFull * 100
	}
	largestGroup := 0
	for _, count := range groupCount {
		if count > largestGroup {
			largestGroup = count
		}
	}
	switch {
	case largestGroup >= 3:
		result.Group = groupFullBonus * 100
	case largestGroup >= 2:
		result.Group = groupPairBonus * 100
	}
	switch len(jobCount) {
	case 3:
		result.Job = jobFullBonus * 100
	case 2:
		result.Job = jobPairBonus * 100
	}
	result.Total = result.Base + result.Cards + result.Group + result.Job + result.Weak - result.Resist + result.Position + result.PositionFull
	return result
}

var slotPermutations = [][3]int{
	{0, 1, 2},
	{0, 2, 1},
	{1, 0, 2},
	{1, 2, 0},
	{2, 0, 1},
	{2, 1, 0},
}

// Recommend returns the highest win-rate assignments for the owned cards.
// Equal rates prefer the larger battle-time reduction.
func Recommend(floor FloorDef, owned []OwnedCard, limit int) []Team {
	usable := make([]OwnedCard, 0, len(owned))
	for _, card := range owned {
		if card.Count <= 0 {
			continue
		}
		if _, ok := CardByID(card.ID); !ok {
			continue
		}
		usable = append(usable, card)
	}
	if limit <= 0 || len(usable) < 3 {
		return nil
	}
	best := make([]Team, 0, limit)
	for i := 0; i < len(usable); i++ {
		for j := i + 1; j < len(usable); j++ {
			for k := j + 1; k < len(usable); k++ {
				trio := [3]OwnedCard{usable[i], usable[j], usable[k]}
				for _, perm := range slotPermutations {
					var placed [3]Placement
					for slot := 0; slot < 3; slot++ {
						card := trio[perm[slot]]
						def, _ := CardByID(card.ID)
						placed[slot] = Placement{Card: def, Tiredness: card.Tiredness, Slot: slotOrder[slot]}
					}
					team := Team{Placements: placed, Breakdown: Rate(floor, placed[:])}
					best = keepTeam(best, team, limit)
				}
			}
		}
	}
	return best
}

func keepTeam(best []Team, team Team, limit int) []Team {
	if len(best) < limit {
		best = append(best, team)
		sortTeams(best)
		return best
	}
	if !teamBetter(team, best[len(best)-1]) {
		return best
	}
	best[len(best)-1] = team
	sortTeams(best)
	return best
}

func sortTeams(teams []Team) {
	for i := 1; i < len(teams); i++ {
		item := teams[i]
		j := i
		for j > 0 && teamBetter(item, teams[j-1]) {
			teams[j] = teams[j-1]
			j--
		}
		teams[j] = item
	}
}

func teamBetter(a, b Team) bool {
	if a.Breakdown.Total != b.Breakdown.Total {
		return a.Breakdown.Total > b.Breakdown.Total
	}
	if a.Breakdown.TimeReduceMS != b.Breakdown.TimeReduceMS {
		return a.Breakdown.TimeReduceMS > b.Breakdown.TimeReduceMS
	}
	for i := 0; i < 3; i++ {
		if a.Placements[i].Card.ID != b.Placements[i].Card.ID {
			return a.Placements[i].Card.ID < b.Placements[i].Card.ID
		}
	}
	return false
}
