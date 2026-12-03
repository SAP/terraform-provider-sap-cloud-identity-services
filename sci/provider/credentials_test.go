package provider

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/dnaeon/go-vcr.v3/cassette"
)

func TestRedactCredentials(t *testing.T) {
	for _, value := range []string{"synthetic-credential", "synthetic-\"quoted\"-credential\\suffix"} {
		for _, indent := range []string{"", "  "} {
			body, err := json.MarshalIndent(map[string]string{
				"secret": value, "clientId": value, "hint": value, "id": "test-id",
				"access_token": value, "base64Certificate": value,
			}, "", indent)
			if err != nil {
				t.Fatal(err)
			}
			i := &cassette.Interaction{
				Request:  cassette.Request{Body: string(body)},
				Response: cassette.Response{Body: string(body)},
			}
			if err := redactCredentials()(i); err != nil {
				t.Fatalf("redactCredentials() failed: %v", err)
			}
			var got map[string]string
			if err := json.Unmarshal([]byte(i.Response.Body), &got); err != nil {
				t.Fatalf("redactCredentials() produced invalid JSON: %v", err)
			}
			for _, key := range []string{"secret", "clientId", "hint", "access_token"} {
				if got[key] != "REDACTED" {
					t.Errorf("redactCredentials() field %s was not fully redacted", key)
				}
			}
			if got["id"] != "test-id" {
				t.Errorf("redactCredentials() id = %q, want test-id", got["id"])
			}
			const redactedCertificate = "-----BEGIN CERTIFICATE-----\nredacted\n-----END CERTIFICATE-----"
			if got["base64Certificate"] != redactedCertificate {
				t.Error("redactCredentials() response certificate was not fully redacted")
			}
			var request map[string]string
			if err := json.Unmarshal([]byte(i.Request.Body), &request); err != nil {
				t.Fatalf("redactCredentials() produced invalid request JSON: %v", err)
			}
			if request["base64Certificate"] != redactedCertificate {
				t.Error("redactCredentials() request certificate was not fully redacted")
			}
		}
	}
}

func TestApplicationSecretFixturesRedacted(t *testing.T) {
	paths, err := filepath.Glob("fixtures/*application_secret*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no application secret fixtures found")
	}
	fields := regexp.MustCompile(`"(secret|clientId|hint)"\s*:\s*("(?:[^"\\]|\\.)*")`)
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			c, err := cassette.Load(strings.TrimSuffix(path, ".yaml"))
			if err != nil {
				t.Fatal(err)
			}
			for _, i := range c.Interactions {
				for _, match := range fields.FindAllStringSubmatch(i.Response.Body, -1) {
					if match[2] != `"REDACTED"` {
						// Never print credentials in test failure output.
						t.Errorf("interaction %d: response field %s must be REDACTED", i.ID, match[1])
					}
				}
			}
		})
	}
}
