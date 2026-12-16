// Package gitrepo ports utils/git.ts: initializes a project repository with a private remote on
// the git domain, deletes an app's repositories and adds the apps as submodules, each app its own
// repo with README links to the others. Every repo it creates gets LF line endings
// (.gitattributes from generators/init_configs/gen_line_endings.ts).
package gitrepo

import (
	_ "embed"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/run"
	"github.com/Macioa/imm_stack_install/internal/settings"
)

// Branch ports BRANCH.
const Branch = "main"

// Gitattributes ports gitattributes (generators/init_configs/gen_line_endings.ts), byte for byte.
//
//go:embed gitattributes.txt
var Gitattributes string

var (
	dotGit   = regexp.MustCompile(`\.git$`)
	trailing = regexp.MustCompile(`/+$`)
	scheme   = regexp.MustCompile(`^https?://`)
	urlLine  = regexp.MustCompile(`url\s*=\s*(\S+)`)
	urlSplit = regexp.MustCompile(`[/:]`)
)

// DomainURL ports domainUrl: "github.com/my_org", "https://github.com/my_org/" or "my_org.git"
// as https://github.com/my_org.
func DomainURL(gitDomain string) string {
	trimmed := trailing.ReplaceAllString(dotGit.ReplaceAllString(gitDomain, ""), "")
	if scheme.MatchString(trimmed) {
		return trimmed
	}
	return "https://" + trimmed
}

// DomainOwner ports domainOwner: the user or org gh creates repositories under.
func DomainOwner(gitDomain string) string { return path.Base(DomainURL(gitDomain)) }

// RemoteURL ports remoteUrl.
func RemoteURL(gitDomain, repo string) string { return DomainURL(gitDomain) + "/" + repo + ".git" }

// AppRepoName ports appRepoName: the lib is <project>_lib, every other app keeps its folder name.
func AppRepoName(dir, projectName string) string {
	if dir == projectName {
		return projectName + "_lib"
	}
	return dir
}

// RepoVisibility ports repoVisibility: "private" unless the gitPrivate setting is "false".
func RepoVisibility() string {
	if settings.Get("gitPrivate") == "false" {
		return "public"
	}
	return "private"
}

// RepoCommands ports repoCommands: repo on the owner, then a first commit on main pushed to it.
func RepoCommands(gitDomain, repo, visibility string) []string {
	owner := DomainOwner(gitDomain)
	return []string{
		"gh repo view " + owner + "/" + repo + " --json name || gh repo create " + owner + "/" + repo + " --" + visibility,
		"git init",
		"git config core.autocrlf false",
		"git add -A",
		`git commit -m "Initial commit"`,
		"git branch -M " + Branch,
		"git remote add origin " + RemoteURL(gitDomain, repo),
		"git push -u origin " + Branch,
	}
}

// InitGitRepository ports initGitRepository.
func InitGitRepository(projectDir, gitDomain string) error {
	logx.Log(1, "BLUE", "\nInitializing git repository...")
	WriteLineEndings(projectDir)
	return run.All(projectDir, RepoCommands(gitDomain, filepath.Base(projectDir), RepoVisibility()), run.Opts{Caller: "initGitRepository"})
}

// SubmoduleRepos ports submoduleRepos: owner/repo of every submodule url in .gitmodules.
func SubmoduleRepos(umbrellaDir string) []string {
	raw, err := os.ReadFile(filepath.Join(umbrellaDir, ".gitmodules"))
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, m := range urlLine.FindAllStringSubmatch(string(raw), -1) {
		parts := urlSplit.Split(dotGit.ReplaceAllString(m[1], ""), -1)
		if len(parts) > 2 {
			parts = parts[len(parts)-2:]
		}
		out = append(out, strings.Join(parts, "/"))
	}
	return out
}

// DeleteRepositories lists the repos DeleteAppRepositories deletes: the umbrella's repo and every
// child repo (.gitmodules entries plus every app folder), run from the umbrella or its parent.
func DeleteRepositories(appName, gitDomain, dir string) []string {
	owner := DomainOwner(gitDomain)
	umbrella := filepath.Join(dir, appName+"_umbrella")
	if exists(filepath.Join(dir, "apps")) {
		umbrella = dir
	}
	repos := []string{owner + "/" + appName + "_umbrella"}
	repos = append(repos, SubmoduleRepos(umbrella)...)
	for _, app := range Apps(filepath.Join(umbrella, "apps")) {
		repos = append(repos, owner+"/"+AppRepoName(app, appName))
	}
	return unique(repos)
}

// DeleteAppRepositories ports deleteAppRepositories.
func DeleteAppRepositories(appName, gitDomain, dir string) error {
	if gitDomain == "" {
		return fmt.Errorf("Git domain is required to delete remote repositories")
	}
	logx.Log(1, "BLUE", "\nDeleting repositories for app: "+appName)
	cmds := []string{}
	for _, repo := range DeleteRepositories(appName, gitDomain, dir) {
		cmds = append(cmds, "gh repo delete "+repo+" --yes || true")
	}
	return run.All(os.TempDir(), cmds, run.Opts{Caller: "deleteAppRepositories"})
}

// WriteLineEndings ports writeLineEndings: an existing .gitattributes is kept.
func WriteLineEndings(repoDir string) {
	file := filepath.Join(repoDir, ".gitattributes")
	if !exists(file) {
		_ = os.WriteFile(file, []byte(Gitattributes), 0o644)
	}
}

// Apps ports the readdir + isApp filter: app folders hold a mix.exs or package.json
// (apps/node_modules and apps/lint are not apps).
func Apps(appsDir string) []string {
	entries, _ := os.ReadDir(appsDir)
	out := []string{}
	for _, e := range entries {
		dir := filepath.Join(appsDir, e.Name())
		if e.IsDir() && (exists(filepath.Join(dir, "mix.exs")) || exists(filepath.Join(dir, "package.json"))) {
			out = append(out, e.Name())
		}
	}
	return out
}

const (
	LinksStart = "<!-- immgit:repos -->"
	LinksEnd   = "<!-- /immgit:repos -->"
)

// LinksBlock ports linksBlock: an app README's links to the umbrella and every other app.
func LinksBlock(app string, apps []string, gitDomain, projectName string) string {
	link := func(repo string) string { return "[" + repo + "](" + DomainURL(gitDomain) + "/" + repo + ")" }
	lines := []string{LinksStart, "## Repositories", "", "Part of " + link(projectName+"_umbrella") + ". Other apps:", ""}
	for _, other := range apps {
		if other != app {
			lines = append(lines, "- "+link(AppRepoName(other, projectName))+" (`apps/"+other+"`)")
		}
	}
	return strings.Join(append(lines, LinksEnd), "\n")
}

// UmbrellaLinksBlock ports umbrellaLinksBlock: the umbrella README's list of every app repo.
func UmbrellaLinksBlock(apps []string, gitDomain, projectName string) string {
	lines := []string{LinksStart, "## Repositories", "", "Apps in this project:", ""}
	for _, app := range apps {
		repo := AppRepoName(app, projectName)
		lines = append(lines, "- ["+repo+"]("+DomainURL(gitDomain)+"/"+repo+") (`apps/"+app+"`)")
	}
	return strings.Join(append(lines, LinksEnd), "\n")
}

var trailingSpace = regexp.MustCompile(`\s*$`)

// ReadmeWithLinks is the README text with the links block written or replaced.
func ReadmeWithLinks(current, block string) string {
	from, to := strings.Index(current, LinksStart), strings.Index(current, LinksEnd)
	if from >= 0 && to > from {
		return current[:from] + block + current[to+len(LinksEnd):]
	}
	return trailingSpace.ReplaceAllString(current, "") + "\n\n" + block + "\n"
}

// WriteReadmeLinks ports writeReadmeLinks: the rest of the README is kept.
func WriteReadmeLinks(appPath, block string) {
	file := filepath.Join(appPath, "README.md")
	current := "# " + filepath.Base(appPath) + "\n"
	if raw, err := os.ReadFile(file); err == nil {
		current = string(raw)
	}
	if next := ReadmeWithLinks(current, block); next != current {
		_ = os.WriteFile(file, []byte(next), 0o644)
	}
}

func initAppRepository(appPath, repo, gitDomain, visibility, links string) error {
	WriteLineEndings(appPath)
	WriteReadmeLinks(appPath, links)
	return run.All(appPath, RepoCommands(gitDomain, repo, visibility), run.Opts{Caller: "git"})
}

// AddGitSubmodules ports addGitSubmodules: each app its own repo, one at a time (parallel pushes
// collide in the credential helper), then the umbrella's submodules.
func AddGitSubmodules(projectDir, appsDir, gitDomain string) error {
	logx.Log(1, "BLUE", "\nSetting up git submodules...")
	dirs := Apps(appsDir)
	project := strings.TrimSuffix(filepath.Base(projectDir), "_umbrella")
	visibility := RepoVisibility()
	cmds := []string{}
	for _, dir := range dirs {
		cmds = append(cmds, "git rm -r -q --cached apps/"+dir+" || true")
	}
	for _, dir := range dirs {
		cmds = append(cmds, "git submodule add "+RemoteURL(gitDomain, AppRepoName(dir, project))+" apps/"+dir)
	}
	cmds = append(cmds, "git add README.md", `git commit -m "Add app submodules"`, "git push -u origin "+Branch)
	for _, dir := range dirs {
		if err := initAppRepository(filepath.Join(appsDir, dir), AppRepoName(dir, project), gitDomain, visibility, LinksBlock(dir, dirs, gitDomain, project)); err != nil {
			logx.Log(1, "RED", "Error setting up submodules: "+err.Error())
			return err
		}
	}
	WriteReadmeLinks(projectDir, UmbrellaLinksBlock(dirs, gitDomain, project))
	if err := run.All(projectDir, cmds, run.Opts{Caller: "git"}); err != nil {
		logx.Log(1, "RED", "Error setting up submodules: "+err.Error())
		return err
	}
	return nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func unique(in []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, s := range in {
		if !seen[s] {
			seen[s], out = true, append(out, s)
		}
	}
	return out
}
