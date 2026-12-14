package commands

import (
	"strings"
	"testing"
)

func TestMaskForSharing(t *testing.T) {
	in := "host=build-runner server: private-node https://build.example.invalid:8443/path 192.0.2.12 [2001:db8::8] ::1 192.0.2.9:8080 https://single-node/path user@ssh-node ssh direct-node \"api_key\": \"structured-secret\" token=verysecret\n-----BEGIN PRIVATE KEY-----\nprivate-material\n-----END PRIVATE KEY-----\nKeep ordinary prose"
	got := MaskForSharing(in)
	for _, raw := range []string{"build-runner", "private-node", "build.example.invalid", "192.0.2.12", "2001:db8::8", "::1", "192.0.2.9", "single-node", "ssh-node", "direct-node", "structured-secret", "verysecret", "private-material"} {
		if strings.Contains(got, raw) {
			t.Errorf("unmasked %q: %s", raw, got)
		}
	}
	if !strings.Contains(got, "Keep ordinary prose") {
		t.Fatal(got)
	}
	if got := MaskForSharing("-----BEGIN RSA PRIVATE KEY-----\npartial-secret"); strings.Contains(got, "partial-secret") {
		t.Fatal(got)
	}
}

func TestSharingAddressBoundaries(t *testing.T) {
	const in = "Ordinary text. docs.example.invalid. docs.example.invalid:8443 192.0.2.1:80 2001:db8::1 ::1 runner: ready"
	const want = "Ordinary text. [MASKED] [MASKED] [MASKED] [MASKED] [MASKED] runner: ready"
	if got := MaskForSharing(in); got != want {
		t.Fatalf("shared text = %q, want %q", got, want)
	}
}

func TestSharingMasksWholeQuotedValues(t *testing.T) {
	for _, in := range []string{
		`{"password": "fixture\"hidden-part", "status": "visible"}`,
		`API_KEY="fixture\"hidden-part" visible`,
		`tool --token "fixture\"hidden-part" visible`,
	} {
		got := MaskForSharing(in)
		if strings.Contains(got, "hidden-part") || !strings.Contains(got, "visible") || !strings.Contains(got, SharingMarker) {
			t.Errorf("masked %q", got)
		}
	}
}
