package quote

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Ahmad-Mosha/termo/internal/storage"
)

// Defaults for a fresh install.
const (
	DefaultMin = 30 * time.Minute
	DefaultMax = 90 * time.Minute
)

// State holds the settings and where the rotation is. It's saved as JSON so
// the CLI and the daemon share it.
type State struct {
	Off   bool     `json:"off,omitempty"` // zero value means on, so a new install shows quotes
	Min   Duration `json:"min"`
	Max   Duration `json:"max"`
	Quiet *Quiet   `json:"quiet,omitempty"`

	// Next is when the next quote shows. Zero means not scheduled yet.
	Next time.Time `json:"next"`
	// Bag holds the IDs still to show in this round, in order. When it's
	// empty every quote is shuffled back in, so nothing repeats until
	// everything has been shown once.
	Bag []int `json:"bag,omitempty"`
}

func newState() *State {
	return &State{Min: Duration(DefaultMin), Max: Duration(DefaultMax)}
}

// Schedule sets the next quote a random interval after now.
func (s *State) Schedule(now time.Time, intN func(int) int) {
	lo, hi := time.Duration(s.Min), time.Duration(s.Max)
	d := lo
	if spread := int((hi - lo) / time.Second); spread > 0 {
		d += time.Duration(intN(spread+1)) * time.Second
	}
	s.Next = now.Add(d).Truncate(time.Second)
}

// Take returns the next quote of the round, refilling the bag when it's
// empty. IDs that are no longer in the collection are skipped.
func (s *State) Take(intN func(int) int) (Quote, bool) {
	all := byID()
	for range 2 {
		for len(s.Bag) > 0 {
			id := s.Bag[0]
			s.Bag = s.Bag[1:]
			if q, ok := all[id]; ok {
				return q, true
			}
		}
		s.Bag = shuffled(intN)
	}
	return Quote{}, false
}

func shuffled(intN func(int) int) []int {
	ids := make([]int, 0, len(All()))
	for _, q := range All() {
		ids = append(ids, q.ID)
	}
	for i := len(ids) - 1; i > 0; i-- {
		j := intN(i + 1)
		ids[i], ids[j] = ids[j], ids[i]
	}
	return ids
}

// Quiet is a daily window, in minutes after midnight, when no quotes show.
// From can be later than To, for a window that crosses midnight.
type Quiet struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// ParseQuiet reads a window such as "00:00-08:00" or "23:30-7:00".
func ParseQuiet(s string) (*Quiet, error) {
	from, to, ok := strings.Cut(strings.ReplaceAll(s, " ", ""), "-")
	f, okF := parseClock(from)
	t, okT := parseClock(to)
	if !ok || !okF || !okT {
		return nil, fmt.Errorf("can't read %q: use a window like 00:00-08:00", s)
	}
	if f == t {
		return nil, errors.New("the quiet window starts and ends at the same time")
	}
	return &Quiet{From: f, To: t}, nil
}

func parseClock(s string) (int, bool) {
	h, m, ok := strings.Cut(s, ":")
	if !ok {
		m = "0"
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, false
	}
	return hh*60 + mm, true
}

func (q Quiet) String() string {
	return fmt.Sprintf("%02d:%02d-%02d:%02d", q.From/60, q.From%60, q.To/60, q.To%60)
}

// Contains reports whether t falls inside the window.
func (q Quiet) Contains(t time.Time) bool {
	m := t.Hour()*60 + t.Minute()
	if q.From < q.To {
		return m >= q.From && m < q.To
	}
	return m >= q.From || m < q.To
}

// End returns when the window that t is in ends.
func (q Quiet) End(t time.Time) time.Time {
	end := time.Date(t.Year(), t.Month(), t.Day(), q.To/60, q.To%60, 0, 0, t.Location())
	if !end.After(t) {
		end = end.AddDate(0, 0, 1)
	}
	return end
}

// Duration is a time.Duration saved as text, like "1h30m0s".
type Duration time.Duration

func (d Duration) MarshalText() ([]byte, error) { return []byte(time.Duration(d).String()), nil }

func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	*d = Duration(v)
	return err
}

// Store saves the State as JSON. Every read and write holds a file lock.
type Store struct {
	path string
}

// NewStore returns the store kept in dir.
func NewStore(dir string) *Store {
	return &Store{path: filepath.Join(dir, "quote-state.json")}
}

// Path returns the file the state is saved in.
func (s *Store) Path() string { return s.path }

// View loads the state and passes it to fn without saving.
func (s *Store) View(fn func(*State) error) error {
	return s.with(syscall.LOCK_SH, fn)
}

// Update loads the state, lets fn change it and saves the result.
// Nothing is saved if fn returns an error.
func (s *Store) Update(fn func(*State) error) error {
	return s.with(syscall.LOCK_EX, func(st *State) error {
		if err := fn(st); err != nil {
			return err
		}
		data, err := json.MarshalIndent(st, "", "  ")
		if err != nil {
			return err
		}
		return storage.WriteFile(s.path, data)
	})
}

func (s *Store) with(how int, fn func(*State) error) error {
	lock, err := storage.Lock(s.path+".lock", how)
	if err != nil {
		return err
	}
	defer lock.Close()

	st := newState()
	data, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(data, st); err != nil {
			return fmt.Errorf("can't read %s: %w", s.path, err)
		}
	}
	return fn(st)
}
