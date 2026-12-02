package engine

import "testing"

func TestRecurrenceNormalize(t *testing.T) {
	r := Recurrence{Freq: "daily"}
	if err := r.normalize(); err != nil || r.Interval != 1 {
		t.Fatalf("default interval: %v %d", err, r.Interval)
	}
	for _, bad := range []Recurrence{{Freq: "yearly"}, {Freq: "daily", Interval: 400}, {Freq: "daily", Weekdays: []int{1}}, {Freq: "weekly", Weekdays: []int{7}}, {Freq: "weekly", Weekdays: []int{1, 1}}} {
		if bad.normalize() == nil {
			t.Errorf("%+v should be rejected", bad)
		}
	}
}
