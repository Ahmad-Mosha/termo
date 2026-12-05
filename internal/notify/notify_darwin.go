// Package notify shows desktop notifications.
package notify

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Hint tells people what to check when notifications don't appear.
const Hint = "Didn't see it? Allow notifications for Script Editor in System Settings → Notifications."

// AlertHint tells people how to get alerts that stay on screen.
const AlertHint = "For quotes that stay on screen, install alerter: brew install vjeantet/tap/alerter"

// Banner shows a notification in the top-right corner of the screen, with a
// sound.
//
// macOS lists these under Script Editor in System Settings → Notifications,
// and silently drops them if Script Editor isn't allowed to notify.
func Banner(title, message string) error {
	return banner(title, message, "Glass")
}

func banner(title, message, sound string) error {
	// The text travels as arguments rather than being pasted into the
	// script, so a message can't inject AppleScript.
	cmd := exec.Command("/usr/bin/osascript", "-", title, message, sound)
	cmd.Stdin = strings.NewReader(`on run argv
	display notification (item 2 of argv) with title (item 1 of argv) sound name (item 3 of argv)
end run`)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("osascript: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Alerter returns the path of the alerter tool, or "" if it isn't installed.
// The daemon runs under launchd with a short PATH, so Homebrew's folders are
// checked by name too.
func Alerter() string {
	if p, err := exec.LookPath("alerter"); err == nil {
		return p
	}
	for _, p := range []string{"/opt/homebrew/bin/alerter", "/usr/local/bin/alerter"} {
		if _, err := exec.LookPath(p); err == nil {
			return p
		}
	}
	return ""
}

// Alert shows a notification that stays on screen for stay, then closes by
// itself, playing sound. It needs alerter, which macOS lists as its own app
// in System Settings → Notifications, so these settings don't touch
// Banner's. Without alerter it falls back to a banner, which macOS hides
// after a few seconds.
//
// Alert returns once the notification is up; it doesn't wait for it to close.
func Alert(title, message, sound string, stay time.Duration) error {
	path := Alerter()
	if path == "" {
		return banner(title, message, sound)
	}
	cmd := exec.Command(path,
		"--title", title,
		"--message", message,
		"--sound", sound,
		"--timeout", strconv.Itoa(int(stay/time.Second)),
		"--group", "termo-quote", // a new quote replaces one still on screen
	)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("alerter: %w", err)
	}
	go cmd.Wait() // alerter exits when the alert closes
	return nil
}
