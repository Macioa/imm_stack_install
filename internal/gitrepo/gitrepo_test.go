package gitrepo

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDomain(t *testing.T) {
	for in, want := range map[string]string{
		"github.com/my_org":            "https://github.com/my_org",
		"https://github.com/my_org/":   "https://github.com/my_org",
		"http://git.x/my_org.git":      "http://git.x/my_org",
		"github.com/my_org/my_org.git": "https://github.com/my_org/my_org",
	} {
		if got := DomainURL(in); got != want {
			t.Errorf("%s: got %s", in, got)
		}
	}
	if DomainOwner("github.com/my_org/") != "my_org" || RemoteURL("github.com/o", "r") != "https://github.com/o/r.git" {
		t.Fatal("owner/remote")
	}
}

func TestDeleteRepositories(t *testing.T) {
	parent := t.TempDir()
	umbrella := filepath.Join(parent, "todo_umbrella")
	for _, app := range []string{"todo", "todo_web", "todo_ui", "node_modules"} {
		_ = os.MkdirAll(filepath.Join(umbrella, "apps", app), 0o755)
	}
	_ = os.WriteFile(filepath.Join(umbrella, "apps", "todo", "mix.exs"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(umbrella, "apps", "todo_web", "mix.exs"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(umbrella, "apps", "todo_ui", "package.json"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(umbrella, ".gitmodules"), []byte("[submodule \"apps/todo_web\"]\n\turl = https://github.com/o/todo_web.git\n\turl = git@github.com:o/extra.git\n"), 0o644)
	want := []string{"o/todo_umbrella", "o/todo_web", "o/extra", "o/todo_lib", "o/todo_ui"}
	for _, dir := range []string{parent, umbrella} {
		if got := DeleteRepositories("todo", "github.com/o", dir); !reflect.DeepEqual(got, want) {
			t.Errorf("from %s: got %v", dir, got)
		}
	}
}

func TestReadmeLinks(t *testing.T) {
	block := LinksBlock("todo_web", []string{"todo", "todo_web"}, "github.com/o", "todo")
	want := "<!-- immgit:repos -->\n## Repositories\n\nPart of [todo_umbrella](https://github.com/o/todo_umbrella). Other apps:\n\n- [todo_lib](https://github.com/o/todo_lib) (`apps/todo`)\n<!-- /immgit:repos -->"
	if block != want {
		t.Fatalf("got %q", block)
	}
	first := ReadmeWithLinks("# x\n\n", block)
	if first != "# x\n\n"+block+"\n" {
		t.Fatalf("append: %q", first)
	}
	if again := ReadmeWithLinks(first, block); again != first {
		t.Fatal("replace should be stable")
	}
	if !strings.HasSuffix(Gitattributes, "*.ttf binary\n") || !strings.HasPrefix(Gitattributes, "# LF in the repo") {
		t.Fatal("gitattributes")
	}
}
