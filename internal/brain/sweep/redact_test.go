package sweep

import "testing"

func TestRedact(t *testing.T) {
	cases := map[string]string{
		"Authorization: Bearer abc.def-123":                                       "Authorization: [redacted]",
		"curl -H 'Authorization: token ghp_0123456789abcdefABCDEF0123456789abcd'": "curl -H 'Authorization: [redacted]'",
		"password=hunter2 next":                                                   "password=[redacted] next",
		"export TOKEN=s3cr3t":                                                     "export TOKEN=[redacted]",
		"key sk-ant-api03-AAAAAAAAAAAAAAAAAAAAAAAA end":                           "key [redacted] end",
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sgn_abc-123 x":                  "jwt [redacted] x",
		"ghp_0123456789abcdefABCDEF0123456789abcd":                                "[redacted]",
		"-----BEGIN PRIVATE KEY-----\nMIIB\n-----END PRIVATE KEY-----":            "[redacted]",
		"host node-01.mgmt.example.internal stays":                                "host node-01.mgmt.example.internal stays",
		"ring +47 912 34 567 now":                                                 "ring [redacted] now",
		"mobil 91234567.":                                                         "mobil [redacted].",
		"call +1 (555) 123-4567":                                                  "call [redacted]",
		"ip 10.0.15.9 port 9090 and v1.32.4":                                      "ip 10.0.15.9 port 9090 and v1.32.4",
		"GITHUB_TOKEN=x":                                                          "GITHUB_TOKEN=[redacted]",
		"OPENAI_API_KEY=x":                                                        "OPENAI_API_KEY=[redacted]",
		"AWS_SECRET_ACCESS_KEY=x":                                                 "AWS_SECRET_ACCESS_KEY=[redacted]",
		"client_secret=x":                                                         "client_secret=[redacted]",
		"-----BEGIN PRIVATE KEY-----\nMIIB":                                       "[redacted]",
		"date 2026-09-20 and 2026-10-07T10:00:00Z":                                "date 2026-09-20 and 2026-10-07T10:00:00Z",
	}
	for in, want := range cases {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%q) = %q, want %q", in, got, want)
		}
	}
}
