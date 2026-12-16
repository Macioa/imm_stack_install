package securegen

// Ports composite/secure_gen/command.ts (the generation steps; the command lives in internal/cmd/securegen).

import (
	"fmt"
	"os"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

// hasAuthApp ports has_auth_app (composite/add_auth).
func hasAuthApp(a appdata.AppData) bool { _, err := os.Stat(a.AuthAppDir); return err == nil }

// RequireAuthApp ports require_auth_app: auth_tags need the auth app.
func RequireAuthApp(g Generator) error {
	if hasAuthApp(g.App) {
		return nil
	}
	return fmt.Errorf("auth_tags %s need the auth app: run immutable -add_auth first", jsArray(g.AuthTags))
}

// GenServer writes the vault's Phoenix side: entity, core, controllers and the router/config wiring.
func GenServer(g Generator) error {
	return sequence([]func() error{
		func() error { return GenVaultEntity(g) },
		func() error { return GenVaultCore(g) },
		func() error { return GenVaultControllers(g) },
		func() error { return InjectVault(g) },
	})
}

// GenFrontEnd writes the vault origin app and the React components.
func GenFrontEnd(g Generator) error {
	return sequence([]func() error{
		func() error { return GenVaultOrigin(g) },
		func() error { return GenVaultReact(g) },
	})
}
