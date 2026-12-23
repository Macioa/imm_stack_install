package components

// ImmLibs ports utils/imm_libs.ts: the Immutable Elixir libraries, each pinned to a released tag.
var ImmLibs = map[string]string{
	"imm_dep_manager":     "v0.0.2",
	"imm_embed":           "v1.1.0",
	"imm_ql":              "v1.1.0",
	"imm_queue":           "v0.0.2",
	"imm_release_manager": "v0.0.8",
	"imm_spec_n_swag":     "v0.1.1",
}

// ImmLibDep ports immLibDep.
func ImmLibDep(lib string) string {
	return `{:` + lib + `, github: "Macioa/` + lib + `", tag: "` + ImmLibs[lib] + `"}`
}
