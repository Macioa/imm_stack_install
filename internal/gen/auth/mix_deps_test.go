package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const freshMix = `  defp deps do
    [
      {:phoenix, "~> 1.8"},
      {:cors_plug, "~> 3.0"},
      {:shop, in_umbrella: true}
    ]
  end

  defp aliases do
    [
      setup: ["deps.get"],
      "test.db": ["test --include db"]
    ]
  end
`

// The cached auth mix.exs after restoreBasePackages: credo and the alias survived the bundler's run.
const cachedMix = `  defp deps do
    [
      {:phoenix, "~> 1.8"},
      {:cors_plug, "~> 3.0"},
      {:shop_auth_db, in_umbrella: true},
      {:credo, "~> 1.7", only: [:dev, :test], runtime: false},
      {:shop, in_umbrella: true}
    ]
  end

  defp aliases do
    [
      setup: ["deps.get"],
      "ithibati.check": ["compile", "ithibati.doctor", "credo --checks Ithibati"],
      "test.db": ["test --include db"]
    ]
  end
`

func TestWriteAuthDepsAddsCredoAndAliasOnce(t *testing.T) {
	for name, mix := range map[string]string{"fresh": freshMix, "cached": cachedMix} {
		file := filepath.Join(t.TempDir(), "mix.exs")
		if err := writeAuthDeps(file, mix); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(file)
		out := string(raw)
		for _, once := range []string{"{:credo,", `"ithibati.check":`, "{:pbkdf2_elixir,", "{:ithibati,", "{:nimble_totp,", "{:cors_plug,"} {
			if n := strings.Count(out, once); n != 1 {
				t.Errorf("%s: %s appears %d times, want 1\n%s", name, once, n, out)
			}
		}
	}
	file := filepath.Join(t.TempDir(), "mix.exs")
	_ = writeAuthDeps(file, freshMix)
	raw, _ := os.ReadFile(file)
	want := "{:pbkdf2_elixir, \"~> 3.0\"},\n      {:ithibati, \"~> 0.11\"},\n      {:nimble_totp, \"~> 1.0\"},\n      {:credo, \"~> 1.7\", only: [:dev, :test], runtime: false},\n      {:cors_plug, \"~> 3.0\"},"
	if !strings.Contains(string(raw), want) {
		t.Errorf("fresh mix.exs lost the TS dep order:\n%s", raw)
	}
}
