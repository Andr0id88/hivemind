package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCheckpointProtocolAndBlockingExit(t *testing.T) {
	var out, err bytes.Buffer
	if code := run([]string{"checkpoint", "protocol"}, &out, &err); code != 0 || out.String() != "hivemind-checkpoint-v1\n" {
		t.Fatalf("%d %s %s", code, &out, &err)
	}
	out.Reset()
	err.Reset()
	if code := run([]string{"checkpoint", "hook"}, &out, &err); code != 2 || out.Len() != 0 || !strings.Contains(err.String(), "prompt blocked") {
		t.Fatalf("hook failure must block without model context: %d %s %s", code, &out, &err)
	}
}
