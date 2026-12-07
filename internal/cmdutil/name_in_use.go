package cmdutil

import (
	"fmt"
	"os"
)

// NameInUse ports utils/name_in_use.ts exit_if_name_in_use: add_* commands only take names not
// yet used, so any existing path means the name is taken and nothing is generated.
func NameInUse(paths []string, label, name string) error {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("%s name %q is already in use (%s). Choose a unique name.", label, name, p)
		}
	}
	return nil
}
