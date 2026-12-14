package tower

import "testing"

func TestFloor17RateMatchesClient(t *testing.T) {
	floor, ok := FloorByNumber(17)
	if !ok {
		t.Fatal("missing floor 17")
	}
	// 鲁拉里 / 梅林 / 宝物猎人, full shields. The floor history records 54.79%.
	placed := []Placement{
		place(t, 18, 0, SlotAssault),
		place(t, 20, 0, SlotTactics),
		place(t, 24, 0, SlotSupport),
	}
	got := Rate(floor, placed)
	if got.Total != 5479 {
		t.Fatalf("floor 17 rate = %d, want 5479", got.Total)
	}
}

func TestFloor19RateMatchesScreenshot(t *testing.T) {
	floor, _ := FloorByNumber(19)
	// 托尔维斯 full, 波德拉 one shield used, 卡兹文 full. The client showed 58.59%.
	placed := []Placement{
		place(t, 13, 0, SlotAssault),
		place(t, 34, 1, SlotTactics),
		place(t, 14, 0, SlotSupport),
	}
	got := Rate(floor, placed)
	if got.Total != 5859 {
		t.Fatalf("floor 19 rate = %d, want 5859", got.Total)
	}
	if got.Weak != 564 || got.Group != 300 || got.Job != 400 || got.Position != 900 || got.PositionFull != 500 {
		t.Fatalf("breakdown = %+v", got)
	}
	if got.TimeReduceMS != 27000 {
		t.Fatalf("time reduce = %d, want 27000", got.TimeReduceMS)
	}
}

func TestFloor19RateAfterTheRecordedAttempt(t *testing.T) {
	floor, _ := FloorByNumber(19)
	// The battle packet's 53.79% is this team after one more use on each card
	// would be tiredness 2/3/2, so the attempt itself used 1/2/1.
	placed := []Placement{
		place(t, 13, 1, SlotAssault),
		place(t, 34, 2, SlotTactics),
		place(t, 14, 1, SlotSupport),
	}
	if got := Rate(floor, placed).Total; got != 5379 {
		t.Fatalf("post-attempt rate = %d, want 5379", got)
	}
}

func TestRecommendPrefersMatchingSlots(t *testing.T) {
	floor, _ := FloorByNumber(19)
	owned := []OwnedCard{{ID: 13, Count: 1}, {ID: 34, Count: 1, Tiredness: 1}, {ID: 14, Count: 1}}
	teams := Recommend(floor, owned, 1)
	if len(teams) != 1 {
		t.Fatalf("teams = %d", len(teams))
	}
	got := teams[0]
	if got.Breakdown.Total != 5859 {
		t.Fatalf("recommended rate = %d", got.Breakdown.Total)
	}
	if got.Placements[0].Card.ID != 13 || got.Placements[1].Card.ID != 34 || got.Placements[2].Card.ID != 14 {
		t.Fatalf("slots = %d %d %d", got.Placements[0].Card.ID, got.Placements[1].Card.ID, got.Placements[2].Card.ID)
	}
}

func place(t *testing.T, id, tiredness int, slot string) Placement {
	t.Helper()
	card, ok := CardByID(id)
	if !ok {
		t.Fatalf("missing card %d", id)
	}
	return Placement{Card: card, Tiredness: tiredness, Slot: slot}
}
