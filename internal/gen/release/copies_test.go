package release

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
)

// The compose files and component dockerfiles are written by this package (add_mobile) and by
// initdocker (every other command): both copies must write the same bytes.
func TestDockerCopiesMatch(t *testing.T) {
	for _, a := range []appdata.AppData{queueFixture(t, "lambda"), fixture(t)} {
		copiesMatch(t, a)
	}
}

func copiesMatch(t *testing.T, a appdata.AppData) {
	cs := GetComponents(a)
	ics := initdocker.Servable(components.GetComponents(a))
	write := []func() (string, error){
		func() (string, error) { return initdocker.GenDockerCompose(a, ics) },
		func() (string, error) { return initdocker.GenDockerComposeCluster(a, ics) },
		func() (string, error) { return initdocker.GenDockerComposeIsolated(a, ics) },
	}
	mine := []string{singleCompose(a, Servable(cs)), clusterCompose(a, Servable(cs)), isolatedCompose(a, Servable(cs))}
	for i, w := range write {
		file, err := w()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(file)
		if string(raw) != mine[i] {
			t.Fatalf("%s differs:\n%s\n---\n%s", filepath.Base(file), raw, mine[i])
		}
	}
	for _, c := range components.GetComponents(a) {
		files, err := initdocker.GenDockerComponent(a, c)
		if err != nil || len(files) != 1 {
			t.Fatal(err, files)
		}
		raw, _ := os.ReadFile(files[0])
		if want := ComponentDockerfile(Component{c.Name, c.App, c.Kind, c.Aspects}); string(raw) != want {
			t.Fatalf("%s differs:\n%s\n---\n%s", c.Name, raw, want)
		}
	}
}
