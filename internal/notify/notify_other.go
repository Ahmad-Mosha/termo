//go:build !darwin

package notify

import (
	"os/exec"
	"strconv"
	"time"
)

// Hint tells people what to check when notifications don't appear.
const Hint = "Didn't see it? Check that notify-send is installed and a notification daemon is running."

// AlertHint is empty outside macOS: notify-send already honors Alert's time.
const AlertHint = ""

// Banner shows a desktop notification with notify-send.
func Banner(title, message string) error {
	return exec.Command("notify-send", "--app-name=termo", title, message).Run()
}

// Alerter is a macOS tool; it's never used here.
func Alerter() string { return "" }

// Alert shows a desktop notification that stays for stay. The sound is up to
// the notification daemon.
func Alert(title, message, _ string, stay time.Duration) error {
	ms := strconv.Itoa(int(stay / time.Millisecond))
	return exec.Command("notify-send", "--app-name=termo", "--expire-time="+ms, title, message).Run()
}
