package habit

import "testing"

func TestStreakOf(t *testing.T) {
	// S: cumplido, N: incumplido, _: neutral sin cumplir.
	for _, tt := range []struct {
		name, periods string
		want          Streak
	}{
		{"sin historia", "", Streak{}},
		{"en curso por debajo del objetivo (CA-45)", "SSSS_", Streak{Current: 4, Best: 4}},
		{"en curso cumplido (CA-45)", "SSSSS", Streak{Current: 5, Best: 5}},
		{"primer incumplido (CA-47)", "SSSSN", Streak{Current: 4, Best: 4, Paused: true}},
		{"en pausa con uno en curso", "SSSSN_", Streak{Current: 4, Best: 4, Paused: true}},
		{"dos incumplidos seguidos (CA-47)", "SSSSNN", Streak{Best: 4}},
		{"recuperación", "SSSSNS", Streak{Current: 5, Best: 5}},
		{"incumplidos alternados", "SNSNSN", Streak{Current: 3, Best: 3, Paused: true}},
		{"un neutral no separa dos incumplidos", "SSN_N", Streak{Best: 2}},
		{"racha nueva menor que la mejor", "SSSNNS", Streak{Current: 1, Best: 3}},
		{"sin racha no hay pausa", "NNN", Streak{}},
	} {
		periods := make([]StreakPeriod, len(tt.periods))
		for i, p := range tt.periods {
			periods[i] = StreakPeriod{Met: p == 'S', Neutral: p == '_'}
		}
		if got := StreakOf(periods); got != tt.want {
			t.Errorf("%s: StreakOf(%s) = %+v; se esperaba %+v", tt.name, tt.periods, got, tt.want)
		}
	}
}
