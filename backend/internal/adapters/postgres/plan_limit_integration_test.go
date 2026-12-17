//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	settingsapp "github.com/cassa10/kaizen-gaucho/backend/internal/app/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// Encolamos ambas escrituras antes de soltar la cuenta. La segunda debe ver el
// resultado de la primera, incluso si todavía no existe la fila de preferencias.
func TestPlanLimitConcurrent(t *testing.T) {
	for _, tc := range []struct {
		name               string
		kanban, limitFirst bool
		initial            int
	}{
		{"plan primero", false, false, settings.DefaultMaxSecondaries},
		{"límite antes del plan", false, true, settings.DefaultMaxSecondaries},
		{"Kanban primero", true, false, settings.DefaultMaxSecondaries},
		{"límite antes de Kanban", true, true, settings.DefaultMaxSecondaries},
		{"plan con máximo guardado", false, false, 2},
		{"límite antes de Kanban con máximo guardado", true, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			p := newPlanEnv(t, e)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			uid := p.user.ID
			if tc.initial != settings.DefaultMaxSecondaries {
				setMaxSecondaries(t, p, tc.initial)
			}
			id := p.action(t, "Secundaria")
			planID := e.newID()
			day, date := planDate, planActionDate
			if tc.kanban {
				day, date = planDate2, planActionDate.AddDate(0, 0, 1)
			}
			svc := settingsapp.NewService(NewSettingsRepository(e.pool), clock.Fake{T: planActionDate.Add(12 * time.Hour)})
			lower := func() error {
				zero := 0
				_, err := svc.Save(ctx, uid, inbound.SettingsInput{MaxSecondaries: &zero})
				return err
			}
			add := func() error {
				if tc.kanban {
					return p.repo.SetActionDay(ctx, uid, id, &date, &day, nil, planID)
				}
				return p.repo.SavePlan(ctx, uid, dailyplan.Plan{ID: planID, Date: day, SecondaryIDs: []string{id}}, date)
			}

			first, second := add, lower
			want := settings.ErrPlanExceedsMaxSecondaries
			if tc.limitFirst {
				first, second = lower, add
				want = dailyplan.ErrTooManySecondaries
				if tc.kanban {
					want = dailyplan.ErrPlanFull
				}
			}
			holder, pid := lockRow(t, e, "users", "id = $1", uid)
			one, two := make(chan error, 1), make(chan error, 1)
			go func() { one <- first() }()
			waitBlockedBy(t, e, pid, 1)
			go func() { two <- second() }()
			waitBlockedBy(t, e, pid, 2)
			if err := holder.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			err1, err2 := <-one, <-two
			if err1 != nil || !errors.Is(err2, want) {
				t.Errorf("primera = %v, segunda = %v; se esperaba nil y %v", err1, err2, want)
			}
			limit, err := p.repo.MaxSecondaries(ctx, uid)
			if err != nil {
				t.Fatal(err)
			}
			plan := p.get(t, day)
			if tc.limitFirst {
				if limit != 0 || plan.ID != "" || readActionDate(t, e, id) != nil {
					t.Errorf("máximo = %d, plan = %+v; se esperaba 0 sin plan ni fecha", limit, plan)
				}
			} else if limit != tc.initial || len(plan.SecondaryIDs) != 1 || plan.SecondaryIDs[0] != id {
				t.Errorf("máximo = %d, plan = %+v; se esperaba el máximo inicial y una secundaria", limit, plan)
			}
		})
	}
}
