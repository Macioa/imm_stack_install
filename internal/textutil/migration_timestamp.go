package textutil

import "time"

// MigrationTimestamp ports migration_timestamp (utils/migration_timestamp.ts): the version an Ecto
// migration's file name starts with, the UTC time to the second.
func MigrationTimestamp() string { return time.Now().UTC().Format("20060102150405") }
