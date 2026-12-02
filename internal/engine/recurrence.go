package engine

// Recurrence is how a commitment repeats ("rent, monthly"). Events, reminders and routines are the person's calendar, not the engine's.
type Recurrence struct {
	Freq     string `json:"freq" jsonschema:"daily, weekly or monthly"`
	Interval int    `json:"interval,omitempty" jsonschema:"repeat every N days/weeks/months, 1-365, default 1"`
	Weekdays []int  `json:"weekdays,omitempty" jsonschema:"weekly only: days of the week, 0 = Sunday to 6 = Saturday; empty repeats on the due date's weekday"`
}

func (r *Recurrence) normalize() error {
	if !oneOf(r.Freq, "daily", "weekly", "monthly") {
		return invalid("recurrence.freq must be daily, weekly or monthly")
	}
	if r.Interval == 0 {
		r.Interval = 1
	}
	if r.Interval < 1 || r.Interval > 365 {
		return invalid("recurrence.interval must be 1-365")
	}
	if len(r.Weekdays) > 0 && r.Freq != "weekly" {
		return invalid("recurrence.weekdays applies to weekly recurrence only")
	}
	seen := map[int]bool{}
	for _, d := range r.Weekdays {
		if d < 0 || d > 6 || seen[d] {
			return invalid("recurrence.weekdays must be unique days 0-6")
		}
		seen[d] = true
	}
	return nil
}
