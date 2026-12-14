package main

import "time"

type Tracker struct {
	Last    time.Time
	Limit   time.Duration
	Days    map[string]int64 // nanoseconds
	Session int64
}

func (t *Tracker) Reset() { t.Last = time.Time{} }
func (t *Tracker) Event(now time.Time) {
	if !t.Last.IsZero() {
		delta := now.Sub(t.Last)
		if delta > 0 && delta <= t.Limit {
			if t.Days == nil {
				t.Days = map[string]int64{}
			}
			start := now.Add(-delta)
			for start.Before(now) {
				y, m, d := start.Date()
				next := time.Date(y, m, d+1, 0, 0, 0, 0, start.Location())
				end := now
				if next.Before(end) {
					end = next
				}
				n := end.Sub(start).Nanoseconds()
				t.Days[start.Format("2006-01-02")] += n
				t.Session += n
				start = end
			}
		}
	}
	t.Last = now
}
