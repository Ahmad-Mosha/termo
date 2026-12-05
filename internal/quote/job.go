package quote

import (
	"math/rand/v2"
	"time"

	"github.com/Ahmad-Mosha/termo/internal/notify"
)

// Job shows a quote whenever one is due. The daemon calls Tick every second.
type Job struct {
	Store   *Store
	Deliver func(Quote) error
	IntN    func(int) int // random source; defaults to math/rand
}

// NewJob returns a job that keeps its state in dir and shows quotes as
// notifications.
func NewJob(dir string) *Job {
	return &Job{Store: NewStore(dir), Deliver: Notify}
}

// Name is how the daemon log refers to the job.
func (j *Job) Name() string { return "quotes" }

// Tick shows a quote if one is due.
//
// After the Mac sleeps through several due times, only one quote shows and
// the next is scheduled from now, so waking up never brings a burst.
func (j *Job) Tick(now time.Time) error {
	var due bool
	err := j.Store.View(func(s *State) error {
		due = !s.Off && !now.Before(s.Next)
		return nil
	})
	if err != nil || !due {
		return err
	}

	intN := j.IntN
	if intN == nil {
		intN = rand.IntN
	}
	var q Quote
	var ok bool
	err = j.Store.Update(func(s *State) error {
		if s.Off || now.Before(s.Next) { // changed since we looked
			return nil
		}
		if s.Next.IsZero() { // first run: wait one interval
			s.Schedule(now, intN)
			return nil
		}
		if s.Quiet != nil && s.Quiet.Contains(now) {
			s.Schedule(s.Quiet.End(now), intN)
			return nil
		}
		q, ok = s.Take(intN)
		s.Schedule(now, intN)
		return nil
	})
	if err != nil || !ok {
		return err
	}
	return j.Deliver(q)
}

// How a quote shows: a soft sound, different from reminders, and on screen
// long enough to read.
const (
	Sound = "Tink"
	Stay  = 10 * time.Second
)

// Notify shows q as a notification: the source is the title and the text is
// the body.
func Notify(q Quote) error {
	return notify.Alert(q.Source, q.Text, Sound, Stay)
}
