package release

import (
	"os"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
)

// Component dockerfiles are written by initdocker (sync_docker) and read back here as the release
// fallback: both copies must write the same bytes.
func TestDockerCopiesMatch(t *testing.T) {
	for _, a := range []appdata.AppData{queueFixture(t, "lambda"), fixture(t)} {
		copiesMatch(t, a)
	}
}

func copiesMatch(t *testing.T, a appdata.AppData) {
	for _, c := range components.GetComponents(a) {
		files, err := initdocker.GenDockerComponent(a, c)
		if err != nil || len(files) != 1 {
			t.Fatal(err, files)
		}
		raw, _ := os.ReadFile(files[0])
		if want := ComponentDockerfile(Component{c.Name, c.App, c.Kind, c.Aspects, c.Port}); string(raw) != want {
			t.Fatalf("%s differs:\n%s\n---\n%s", c.Name, raw, want)
		}
	}
}
