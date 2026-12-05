package quote

import (
	"regexp"
	"testing"
	"time"
	"unicode/utf8"
)

// fixed returns a deterministic random source.
func fixed(n int) int { return n / 2 }

func TestCollection(t *testing.T) {
	all := All()
	if len(all) < 100 {
		t.Fatalf("only %d quotes embedded", len(all))
	}
	marks := regexp.MustCompile(`[\x{0610}-\x{061A}\x{064B}-\x{065F}\x{0670}\x{06D6}-\x{06ED}]`)
	seen := map[int]bool{}
	for _, q := range all {
		if seen[q.ID] {
			t.Errorf("duplicate id %d", q.ID)
		}
		seen[q.ID] = true
		if q.Text == "" || q.Source == "" || q.Theme == "" {
			t.Errorf("quote #%d is missing a field: %+v", q.ID, q)
		}
		// A macOS banner shows about two lines.
		if n := utf8.RuneCountInString(marks.ReplaceAllString(q.Text, "")); n > 95 {
			t.Errorf("quote #%d is %d characters, too long for a notification", q.ID, n)
		}
	}
}

func TestTakeShowsEverythingBeforeRepeating(t *testing.T) {
	s := newState()
	n := len(All())
	seen := map[int]bool{}
	for range n {
		q, ok := s.Take(fixed)
		if !ok {
			t.Fatal("Take found nothing")
		}
		if seen[q.ID] {
			t.Fatalf("quote #%d repeated before the round ended", q.ID)
		}
		seen[q.ID] = true
	}
	if len(s.Bag) != 0 {
		t.Errorf("bag has %d left after a full round", len(s.Bag))
	}
	if _, ok := s.Take(fixed); !ok || len(s.Bag) != n-1 {
		t.Errorf("a new round should start with a full bag, got %d", len(s.Bag))
	}
}

func TestTakeSkipsUnknownIDs(t *testing.T) {
	s := newState()
	s.Bag = []int{-1, -2, All()[0].ID}
	if q, ok := s.Take(fixed); !ok || q.ID != All()[0].ID {
		t.Errorf("got #%d, want #%d", q.ID, All()[0].ID)
	}
}

func TestSchedule(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	s := newState()
	s.Schedule(now, func(int) int { return 0 })
	if got := s.Next.Sub(now); got != DefaultMin {
		t.Errorf("lowest draw: next in %v, want %v", got, DefaultMin)
	}
	s.Schedule(now, func(n int) int { return n - 1 })
	if got := s.Next.Sub(now); got != DefaultMax {
		t.Errorf("highest draw: next in %v, want %v", got, DefaultMax)
	}
	s.Min, s.Max = Duration(time.Hour), Duration(time.Hour)
	s.Schedule(now, func(int) int { t.Fatal("a fixed interval needs no random draw"); return 0 })
	if got := s.Next.Sub(now); got != time.Hour {
		t.Errorf("fixed interval: next in %v, want 1h", got)
	}
}

func TestQuiet(t *testing.T) {
	q, err := ParseQuiet("23:30-7:00")
	if err != nil {
		t.Fatal(err)
	}
	if q.String() != "23:30-07:00" {
		t.Errorf("String() = %s", q)
	}
	day := func(h, m int) time.Time { return time.Date(2026, 12, 6, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		t    time.Time
		want bool
	}{{day(23, 30), true}, {day(2, 0), true}, {day(6, 59), true}, {day(7, 0), false}, {day(12, 0), false}} {
		if got := q.Contains(c.t); got != c.want {
			t.Errorf("Contains(%s) = %v", c.t.Format("15:04"), got)
		}
	}
	if end := q.End(day(23, 45)); !end.Equal(time.Date(2026, 12, 7, 7, 0, 0, 0, time.UTC)) {
		t.Errorf("End before midnight = %v", end)
	}
	if end := q.End(day(3, 0)); !end.Equal(day(7, 0)) {
		t.Errorf("End after midnight = %v", end)
	}
	for _, bad := range []string{"8", "25:00-08:00", "08:00-08:00", "nine-five"} {
		if _, err := ParseQuiet(bad); err == nil {
			t.Errorf("ParseQuiet(%q) should fail", bad)
		}
	}
}

func TestJobTick(t *testing.T) {
	var shown []Quote
	j := &Job{Store: NewStore(t.TempDir()), IntN: fixed, Deliver: func(q Quote) error { shown = append(shown, q); return nil }}
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	state := func() State {
		var s State
		j.Store.View(func(st *State) error { s = *st; return nil })
		return s
	}

	// The first tick only schedules, so installing doesn't pop one up.
	if err := j.Tick(now); err != nil {
		t.Fatal(err)
	}
	next := state().Next
	if len(shown) != 0 || !next.After(now) {
		t.Fatalf("first tick showed %d, next %v", len(shown), next)
	}
	j.Tick(next.Add(-time.Second))
	if len(shown) != 0 {
		t.Fatal("showed a quote before it was due")
	}

	// A Mac that slept for hours shows one quote, then waits a full interval.
	late := next.Add(5 * time.Hour)
	j.Tick(late)
	j.Tick(late.Add(time.Second))
	if len(shown) != 1 {
		t.Fatalf("after waking up showed %d quotes, want 1", len(shown))
	}
	if got := state().Next; got.Before(late.Add(DefaultMin)) {
		t.Errorf("next scheduled %v after waking, want at least %v", got.Sub(late), DefaultMin)
	}

	// Off stops everything.
	j.Store.Update(func(s *State) error { s.Off = true; return nil })
	j.Tick(late.Add(10 * time.Hour))
	if len(shown) != 1 {
		t.Error("showed a quote while off")
	}

	// Inside quiet hours nothing shows, and the next one waits for them to end.
	j.Store.Update(func(s *State) error {
		s.Off, s.Quiet, s.Next = false, &Quiet{From: 0, To: 8 * 60}, time.Time{}.Add(time.Second)
		return nil
	})
	night := time.Date(2026, 12, 7, 2, 0, 0, 0, time.UTC)
	j.Tick(night)
	if len(shown) != 1 {
		t.Error("showed a quote during quiet hours")
	}
	if got := state().Next; got.Before(time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("next is %v, want after quiet hours end", got)
	}
}
