package textutil

import (
	"os"
	"regexp"
	"time"
)

const migrationLayout = "20060102150405"

var migrationVersionRe = regexp.MustCompile(`^(\d{14})_\w+\.exs$`)

// MigrationTimestamp ports migration_timestamp (utils/migration_timestamp.ts): the version an Ecto
// migration's file name starts with, the UTC time to the second.
//
// The port also keeps it after every migration already in dir: -add_auth numbers its cached
// migrations one second apart, up to a few seconds from now, and Ecto refuses two that are equal.
func MigrationTimestamp(dir string) string { return nextMigration(dir, time.Now().UTC()) }

func nextMigration(dir string, now time.Time) string {
	latest := latestMigration(dir)
	if latest.IsZero() || now.Truncate(time.Second).After(latest) {
		return now.Format(migrationLayout)
	}
	return latest.Add(time.Second).Format(migrationLayout)
}

func latestMigration(dir string) time.Time {
	entries, _ := os.ReadDir(dir)
	latest := time.Time{}
	for _, e := range entries {
		m := migrationVersionRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		if t, err := time.Parse(migrationLayout, m[1]); err == nil && t.After(latest) {
			latest = t
		}
	}
	return latest
}
