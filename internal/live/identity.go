package live

import (
	"os"
	"strconv"
	"time"
)

// SameProcessTTY protects read-only screen previews from a PID or pane reused
// after the live-session scan. Start is the kernel start time stored by Scan.
func SameProcessTTY(pid int, start time.Time, tty string) bool {
	if pid <= 0 || start.IsZero() || tty == "" {
		return false
	}
	dir := "/proc/" + strconv.Itoa(pid)
	stat, err := os.ReadFile(dir + "/stat")
	if err != nil {
		return false
	}
	_, ticks, ok := parseStat(stat)
	if !ok {
		return false
	}
	actual := bootTime().Add(time.Duration(ticks) * time.Second / clockTicks)
	if !actual.Equal(start) {
		return false
	}
	current, err := os.Readlink(dir + "/fd/0")
	return err == nil && current == tty
}
