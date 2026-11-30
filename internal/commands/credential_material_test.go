package commands

import "testing"

func TestCredentialMaterialKeepsHostnamesButFlagsSecrets(t *testing.T) {
	if ContainsCredentialMaterial("Use server.example.invalid at 192.0.2.2; read /home/demo/README.md") {
		t.Fatal("ordinary local context treated as secret")
	}
	for _, s := range []string{"token=example-secret", `{"api_key":"example-secret"}`, "-----BEGIN PRIVATE KEY-----\nmaterial"} {
		if !ContainsCredentialMaterial(s) {
			t.Fatal("missed secret", s)
		}
	}
}
