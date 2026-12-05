package cli

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/Ahmad-Mosha/termo/internal/notify"
	"github.com/Ahmad-Mosha/termo/internal/quote"
	"github.com/Ahmad-Mosha/termo/internal/remind"
	"github.com/Ahmad-Mosha/termo/internal/storage"
	"github.com/Ahmad-Mosha/termo/internal/ui"
	"github.com/spf13/cobra"
)

func quoteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "quote",
		Aliases: []string{"q"},
		Short:   "Show a verse, hadith or saying now and then while you work",
		Long: `Every so often the daemon shows a short verse, hadith or saying as a
notification with a soft sound. Nothing repeats until the whole collection
has been shown once. Run it with no subcommand to see the settings.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return quoteStatus(cmd) },
	}
	cmd.AddCommand(quoteOnCmd(), quoteOffCmd(), quoteEveryCmd(), quoteQuietCmd(), quoteNowCmd(), quoteStatusCmd())
	return cmd
}

func quoteStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the settings and when the next quote shows",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return quoteStatus(cmd) },
	}
}

func quoteOnCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "on",
		Short: "Start showing quotes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return quoteUpdate(cmd, "Quotes on", func(s *quote.State, now time.Time) error {
				s.Off = false
				s.Schedule(now, rand.IntN)
				return nil
			})
		},
	}
}

func quoteOffCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "off",
		Short: "Stop showing quotes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return quoteUpdate(cmd, "Quotes off", func(s *quote.State, _ time.Time) error {
				s.Off = true
				return nil
			})
		},
	}
}

func quoteEveryCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "every <interval>",
		Short: "Set how often quotes show: a range or a fixed time",
		Example: `termo quote every 30m-90m
termo quote every 1h`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			lo, hi, err := parseInterval(args[0])
			if err != nil {
				return err
			}
			return quoteUpdate(cmd, "Interval set", func(s *quote.State, now time.Time) error {
				s.Min, s.Max = quote.Duration(lo), quote.Duration(hi)
				s.Schedule(now, rand.IntN)
				return nil
			})
		},
	}
}

func quoteQuietCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "quiet <window|off>",
		Short: "Set daily hours with no quotes, or turn them off",
		Example: `termo quote quiet 00:00-08:00
termo quote quiet off`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.EqualFold(args[0], "off") {
				return quoteUpdate(cmd, "Quiet hours off", func(s *quote.State, _ time.Time) error {
					s.Quiet = nil
					return nil
				})
			}
			q, err := quote.ParseQuiet(args[0])
			if err != nil {
				return err
			}
			return quoteUpdate(cmd, "Quiet hours set", func(s *quote.State, _ time.Time) error {
				s.Quiet = q
				return nil
			})
		},
	}
}

func quoteNowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "now",
		Short: "Show the next quote as a notification right away",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := quoteStore()
			if err != nil {
				return err
			}
			var q quote.Quote
			var ok bool
			err = store.Update(func(s *quote.State) error {
				q, ok = s.Take(rand.IntN)
				return nil
			})
			if err != nil {
				return err
			}
			if !ok {
				return errors.New("the quote collection is empty")
			}
			if err := quote.Notify(q); err != nil {
				return err
			}
			w := ui.Writer(cmd.OutOrStdout())
			ui.Success(w, "Sent quote #%d", q.ID)
			if notify.AlertHint != "" && notify.Alerter() == "" {
				fmt.Fprintln(w, "  "+ui.Faint.Render(notify.AlertHint))
			} else if notify.Alerter() != "" {
				fmt.Fprintln(w, "  "+ui.Faint.Render("Didn't see it? Allow notifications for alerter in System Settings → Notifications."))
			} else {
				fmt.Fprintln(w, "  "+ui.Faint.Render(notify.Hint))
			}
			return nil
		},
	}
}

// parseInterval reads "30m-90m" as a range or "1h" as a fixed interval.
func parseInterval(s string) (lo, hi time.Duration, err error) {
	a, b, isRange := strings.Cut(s, "-")
	if lo, err = remind.ParseDuration(a); err != nil {
		return 0, 0, err
	}
	hi = lo
	if isRange {
		if hi, err = remind.ParseDuration(b); err != nil {
			return 0, 0, err
		}
	}
	switch {
	case lo < time.Minute:
		return 0, 0, errors.New("the interval has to be at least 1m")
	case hi < lo:
		return 0, 0, fmt.Errorf("%s is shorter than %s; put the shorter time first", ui.Compact(hi), ui.Compact(lo))
	}
	return lo, hi, nil
}

func quoteStore() (*quote.Store, error) {
	dir, err := storage.DataDir()
	if err != nil {
		return nil, err
	}
	return quote.NewStore(dir), nil
}

func quoteUpdate(cmd *cobra.Command, done string, fn func(*quote.State, time.Time) error) error {
	store, err := quoteStore()
	if err != nil {
		return err
	}
	now := time.Now()
	if err := store.Update(func(s *quote.State) error { return fn(s, now) }); err != nil {
		return err
	}
	ui.Success(ui.Writer(cmd.OutOrStdout()), "%s", done)
	return quoteStatus(cmd)
}

func quoteStatus(cmd *cobra.Command) error {
	store, err := quoteStore()
	if err != nil {
		return err
	}
	var s quote.State
	if err := store.View(func(st *quote.State) error { s = *st; return nil }); err != nil {
		return err
	}
	w := ui.Writer(cmd.OutOrStdout())
	now := time.Now()

	state := ui.Green.Render("on")
	if s.Off {
		state = ui.Yellow.Render("off")
	}
	every := ui.Compact(time.Duration(s.Min))
	if s.Max != s.Min {
		every += " to " + ui.Compact(time.Duration(s.Max)) + ", at random"
	}
	quiet := "none"
	if s.Quiet != nil {
		quiet = s.Quiet.String()
	}
	next := "after the daemon's next check"
	switch {
	case s.Off:
		next = "-"
	case !s.Next.IsZero():
		next = ui.When(s.Next, now) + ui.Faint.Render(" · "+ui.Until(s.Next, now))
	}
	style := fmt.Sprintf("stays %s, sound %s", ui.Compact(quote.Stay), quote.Sound)
	if notify.AlertHint != "" && notify.Alerter() == "" {
		style = "banner, macOS hides it after a few seconds"
	}
	total := len(quote.All())
	left := len(s.Bag)
	if left == 0 {
		left = total
	}
	for _, row := range [][2]string{
		{"Quotes", state},
		{"Every", every},
		{"Quiet hours", quiet},
		{"Shows as", style},
		{"Next", next},
		{"Collection", fmt.Sprintf("%d quotes, %d left this round", total, left)},
	} {
		fmt.Fprintf(w, "  %s %s\n", ui.Faint.Render(fmt.Sprintf("%-12s", row[0])), row[1])
	}
	if notify.AlertHint != "" && notify.Alerter() == "" {
		fmt.Fprintln(w, "  "+ui.Faint.Render(notify.AlertHint))
	}
	if !s.Off && !daemonRunning() {
		ui.Warning(w, "The daemon isn't running, so no quotes will show. Start it with termo daemon install")
	}
	return nil
}
