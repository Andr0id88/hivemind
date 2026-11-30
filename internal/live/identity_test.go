package live

import (
	"os"
	"strconv"
	"testing"
	"time"
)

func TestSameProcessTTYRejectsReusedPIDAndDifferentTerminal(t *testing.T) {
	pid := os.Getpid()
	dir := "/proc/" + strconv.Itoa(pid)
	stat, err := os.ReadFile(dir + "/stat")
	if err != nil {
		t.Fatal(err)
	}
	_, ticks, ok := parseStat(stat)
	if !ok {
		t.Fatal("process start unavailable")
	}
	started := bootTime().Add(time.Duration(ticks) * time.Second / clockTicks)
	tty, err := os.Readlink(dir + "/fd/0")
	if err != nil {
		t.Fatal(err)
	}
	if !SameProcessTTY(pid, started, tty) {
		t.Fatal("same process not recognized")
	}
	for _, tc := range []struct {
		pid   int
		start time.Time
		tty   string
	}{{pid, started.Add(time.Second), tty}, {pid, started, tty + "-different"}, {pid, time.Time{}, tty}, {-1, started, tty}, {pid, started, ""}} {
		if SameProcessTTY(tc.pid, tc.start, tc.tty) {
			t.Fatal("unverified identity accepted", tc)
		}
	}
}
