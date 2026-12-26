package activity

import (
	"context"
	"testing"
)

func TestNonPositiveTeamLimitsSkipQuery(t *testing.T) {
	repo := &ActivityRepository{}
	for _, limit := range []int{0, -1} {
		for _, owner := range []bool{true, false} {
			rows, err := repo.teamPreviews(context.Background(), 1, "user", owner, limit)
			if err != nil || len(rows) != 0 {
				t.Fatalf("limit %d: %v %v", limit, rows, err)
			}
		}
	}
}
