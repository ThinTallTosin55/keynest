package db

import (
	"context"
	"strings"
	"testing"
)

// A malformed DATABASE_URL must never put the password (or any part of the
// URL) into the error, because the server logs it on startup.
func TestBadURLDoesNotLeakSecrets(t *testing.T) {
	const password = "s3cr%zzt-hunter2"
	bad := []string{
		"postgres://neondb_owner:" + password + "@ep-x.eu-central-1.aws.neon.tech/neondb?sslmode=require", // bad % escape
		"postgres://neondb_owner:" + password + "@ep-x.neon.tech:notaport/neondb",                         // bad port
		"mysql://neondb_owner:s3cret-hunter2@ep-x.neon.tech/neondb",                                       // wrong scheme
		"neondb_owner:s3cret-hunter2@ep-x.neon.tech",                                                      // no scheme
		"postgres:///neondb", // no host
	}
	for _, raw := range bad {
		_, err := Open(context.Background(), raw)
		if err == nil {
			t.Errorf("expected an error for %q", raw)
			continue
		}
		for _, secret := range []string{"hunter2", "s3cr", "neondb_owner", "neon.tech", "%zz", "notaport"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error leaks %q: %v", secret, err)
			}
		}
	}
}

func TestCleanURLStripsChannelBinding(t *testing.T) {
	got, err := cleanURL("postgresql://u:p@ep-x.neon.tech/db?sslmode=require&channel_binding=require")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "channel_binding") || !strings.Contains(got, "sslmode=require") {
		t.Errorf("cleanURL = %q", got)
	}
}
