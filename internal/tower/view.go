package tower

const dailyChallengeLimit = 10

// CardView is one catalog card merged with the account's ownership.
type CardView struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	Grade             string `json:"grade"`
	GradeLabel        string `json:"gradeLabel"`
	Group             string `json:"group"`
	Job               string `json:"job"`
	JobLabel          string `json:"jobLabel"`
	Attr              string `json:"attr"`
	AttrLabel         string `json:"attrLabel"`
	Slot              string `json:"slot"`
	SlotLabel         string `json:"slotLabel"`
	Bonus             int    `json:"bonus"`
	Effective         int    `json:"effective"`
	TimeReduceSeconds int    `json:"timeReduceSeconds"`
	Count             int    `json:"count"`
	Tiredness         int    `json:"tiredness"`
	Shields           int    `json:"shields"`
	Owned             bool   `json:"owned"`
}

// ViewState is the payload for the tower page.
type ViewState struct {
	Synced         bool       `json:"synced"`
	UpdatedAt      int64      `json:"updatedAt"`
	CurrentFloor   int        `json:"currentFloor"`
	HighestCleared int        `json:"highestCleared"`
	Challenges     int        `json:"challenges"`
	UsedToday      int        `json:"usedToday"`
	ChallengeLimit int        `json:"challengeLimit"`
	OwnedSpecies   int        `json:"ownedSpecies"`
	OwnedCopies    int        `json:"ownedCopies"`
	HasTeam        bool       `json:"hasTeam"`
	Team           []int      `json:"team"`
	Cards          []CardView `json:"cards"`
}

// TeamCardView is one card inside a recommended expedition.
type TeamCardView struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	Grade             string `json:"grade"`
	GradeLabel        string `json:"gradeLabel"`
	Slot              string `json:"slot"`
	SlotLabel         string `json:"slotLabel"`
	JobLabel          string `json:"jobLabel"`
	Attr              string `json:"attr"`
	AttrLabel         string `json:"attrLabel"`
	Group             string `json:"group"`
	Tiredness         int    `json:"tiredness"`
	Shields           int    `json:"shields"`
	Bonus             int    `json:"bonus"`
	Effective         int    `json:"effective"`
	TimeReduceSeconds int    `json:"timeReduceSeconds"`
	Count             int    `json:"count"`
}

// TeamView is a three-card expedition and its win-rate breakdown.
type TeamView struct {
	WinRate           int            `json:"winRate"`
	TimeReduceSeconds int            `json:"timeReduceSeconds"`
	Cards             []TeamCardView `json:"cards"`
	Base              int            `json:"base"`
	CardsBonus        int            `json:"cardsBonus"`
	Group             int            `json:"group"`
	Job               int            `json:"job"`
	Weak              int            `json:"weak"`
	Resist            int            `json:"resist"`
	Position          int            `json:"position"`
	PositionFull      int            `json:"positionFull"`
}

// Recommendation is the best expeditions for one floor.
type Recommendation struct {
	Floor           int        `json:"floor"`
	Boss            bool       `json:"boss"`
	BaseRate        int        `json:"baseRate"`
	BaseTimeSeconds int        `json:"baseTimeSeconds"`
	BufPoint        int        `json:"bufPoint"`
	Resist          string     `json:"resist"`
	ResistLabel     string     `json:"resistLabel"`
	Penalty         int        `json:"penalty"`
	Weak            string     `json:"weak"`
	WeakLabel       string     `json:"weakLabel"`
	WeakBonus       int        `json:"weakBonus"`
	Teams           []TeamView `json:"teams"`
	Current         *TeamView  `json:"current"`
	OwnedSpecies    int        `json:"ownedSpecies"`
}

func BuildView(state State) ViewState {
	view := ViewState{
		Synced:         state.Synced,
		UpdatedAt:      state.UpdatedAt,
		CurrentFloor:   state.CurrentFloor,
		HighestCleared: state.HighestCleared,
		Challenges:     state.Challenges,
		UsedToday:      state.UsedToday,
		ChallengeLimit: dailyChallengeLimit,
		Cards:          make([]CardView, 0, len(cardCatalog)),
	}
	if view.CurrentFloor == 0 {
		view.CurrentFloor = 1
	}
	for _, card := range cardCatalog {
		owned := state.Cards[card.ID]
		item := cardView(card, owned)
		view.Cards = append(view.Cards, item)
		if item.Owned {
			view.OwnedSpecies++
			view.OwnedCopies += item.Count
		}
	}
	if state.HasTeam {
		view.HasTeam = true
		view.Team = []int{state.Team[0], state.Team[1], state.Team[2]}
	}
	return view
}

func BuildRecommendation(state State, floorNumber int) Recommendation {
	if floorNumber < 1 || floorNumber > 100 {
		floorNumber = state.CurrentFloor
	}
	if floorNumber < 1 || floorNumber > 100 {
		floorNumber = 1
	}
	floor, _ := FloorByNumber(floorNumber)
	result := Recommendation{
		Floor:           floor.Floor,
		Boss:            floor.Floor%5 == 0,
		BaseRate:        floor.BaseRate,
		BaseTimeSeconds: floor.BaseTimeMS / 1000,
		BufPoint:        floor.BufPoint,
		Resist:          floor.Resist,
		ResistLabel:     AttrLabel(floor.Resist),
		Penalty:         floor.Penalty,
		Weak:            floor.Weak,
		WeakLabel:       AttrLabel(floor.Weak),
		WeakBonus:       floor.WeakBonus,
		OwnedSpecies:    len(state.ownedSlice()),
	}
	for _, team := range Recommend(floor, state.ownedSlice(), 5) {
		result.Teams = append(result.Teams, teamView(team, state))
	}
	if state.HasTeam {
		if current, ok := teamFromIDs(floor, state, state.Team); ok {
			view := teamView(current, state)
			result.Current = &view
		}
	}
	return result
}

func cardView(card CardDef, owned OwnedCard) CardView {
	slot := SlotForJob(card.Job)
	return CardView{
		ID:                card.ID,
		Name:              card.Name,
		Grade:             card.Grade,
		GradeLabel:        GradeLabel(card.Grade),
		Group:             GroupName(card.GroupID),
		Job:               card.Job,
		JobLabel:          JobLabel(card.Job),
		Attr:              card.Attr,
		AttrLabel:         AttrLabel(card.Attr),
		Slot:              slot,
		SlotLabel:         SlotLabel(slot),
		Bonus:             card.Bonus,
		Effective:         card.Bonus * TirednessPercent(owned.Tiredness),
		TimeReduceSeconds: card.TimeReduceMS / 1000,
		Count:             owned.Count,
		Tiredness:         owned.Tiredness,
		Shields:           Shields(owned.Tiredness),
		Owned:             owned.Count > 0,
	}
}

func teamView(team Team, state State) TeamView {
	view := TeamView{
		WinRate:           team.Breakdown.Total,
		TimeReduceSeconds: team.Breakdown.TimeReduceMS / 1000,
		Base:              team.Breakdown.Base,
		CardsBonus:        team.Breakdown.Cards,
		Group:             team.Breakdown.Group,
		Job:               team.Breakdown.Job,
		Weak:              team.Breakdown.Weak,
		Resist:            team.Breakdown.Resist,
		Position:          team.Breakdown.Position,
		PositionFull:      team.Breakdown.PositionFull,
		Cards:             make([]TeamCardView, 0, 3),
	}
	for _, place := range team.Placements {
		owned := state.Cards[place.Card.ID]
		view.Cards = append(view.Cards, TeamCardView{
			ID:                place.Card.ID,
			Name:              place.Card.Name,
			Grade:             place.Card.Grade,
			GradeLabel:        GradeLabel(place.Card.Grade),
			Slot:              place.Slot,
			SlotLabel:         SlotLabel(place.Slot),
			JobLabel:          JobLabel(place.Card.Job),
			Attr:              place.Card.Attr,
			AttrLabel:         AttrLabel(place.Card.Attr),
			Group:             GroupName(place.Card.GroupID),
			Tiredness:         place.Tiredness,
			Shields:           Shields(place.Tiredness),
			Bonus:             place.Card.Bonus,
			Effective:         place.Card.Bonus * TirednessPercent(place.Tiredness),
			TimeReduceSeconds: place.Card.TimeReduceMS / 1000,
			Count:             owned.Count,
		})
	}
	return view
}

func teamFromIDs(floor FloorDef, state State, ids [3]int) (Team, bool) {
	var placed [3]Placement
	for i, id := range ids {
		card, ok := CardByID(id)
		if !ok {
			return Team{}, false
		}
		owned, ok := state.Cards[id]
		if !ok || owned.Count <= 0 {
			return Team{}, false
		}
		placed[i] = Placement{Card: card, Tiredness: owned.Tiredness, Slot: slotOrder[i]}
	}
	return Team{Placements: placed, Breakdown: Rate(floor, placed[:])}, true
}
