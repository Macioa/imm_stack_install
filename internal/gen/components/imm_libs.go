package components

// ImmLibs ports utils/imm_libs.ts: the Immutable Elixir libraries, each pinned to a released tag.
var ImmLibs = map[string]string{
	"imm_dep_manager":     "v0.0.1",
	"imm_queue":           "v0.0.1",
	"imm_release_manager": "v0.0.5",
}

// ImmLibDep ports immLibDep.
func ImmLibDep(lib string) string {
	return `{:` + lib + `, github: "Macioa/` + lib + `", tag: "` + ImmLibs[lib] + `"}`
}
