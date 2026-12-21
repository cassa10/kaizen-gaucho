package habit

// Streak es la racha flexible, contada en períodos cumplidos (RN-59).
type Streak struct {
	Current int
	Best    int
	Paused  bool
}

// StreakPeriod es un período de la historia. Neutral indica que no llegar al objetivo no cuenta como incumplido.
type StreakPeriod struct {
	Met     bool
	Neutral bool
}

// StreakOf recorre los períodos del más antiguo al actual.
func StreakOf(periods []StreakPeriod) Streak {
	var s Streak
	for _, p := range periods {
		switch {
		case p.Met:
			s.Current++
			s.Best = max(s.Best, s.Current)
			s.Paused = false
		case p.Neutral:
		case s.Paused:
			s.Current, s.Paused = 0, false
		default:
			s.Paused = s.Current > 0
		}
	}
	return s
}
