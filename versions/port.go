// Package versions holds the version records, and names the ImmutableStack commit this tool ports.
package versions

import (
	_ "embed"
	"encoding/json"
)

//go:embed port_main.json
var portMain []byte

// PortCommit is the ported commit from port_main.json.
func PortCommit() string {
	record := struct {
		Meta struct {
			Commit string `json:"commit"`
		} `json:"meta"`
	}{}
	_ = json.Unmarshal(portMain, &record)
	return record.Meta.Commit
}
