// Package configpaths ports utils/config_paths.ts. Each Mix env keeps its settings in
// config/<env>/config.exs, external service keys in config/<env>/external_service_keys/<category>.exs
// and connections (Infisical, databases, cluster) in config/<env>/connections/<type>.exs.
package configpaths

import (
	"os"
	"path/filepath"
)

// ConfigEnvs ports CONFIG_ENVS.
var ConfigEnvs = []string{"dev", "test", "prod", "docker"}

func orDot(umbrella string) string {
	if umbrella == "" {
		return "."
	}
	return umbrella
}

func EnvConfigDir(umbrella, env string) string { return filepath.Join(orDot(umbrella), "config", env) }

func EnvConfigFile(umbrella, env string) string {
	return filepath.Join(EnvConfigDir(umbrella, env), "config.exs")
}

// ReleaseConfigFile is the env's config file, or prod's when the env has none: releases are built
// with MIX_ENV=prod.
func ReleaseConfigFile(umbrella, env string) string {
	own := EnvConfigFile(umbrella, env)
	if _, err := os.Stat(own); err == nil {
		return own
	}
	return EnvConfigFile(umbrella, "prod")
}

func EnvKeysDir(umbrella, env string) string {
	return filepath.Join(EnvConfigDir(umbrella, env), "external_service_keys")
}

func EnvKeyFile(umbrella, env, category string) string {
	return filepath.Join(EnvKeysDir(umbrella, env), category+".exs")
}

func EnvConnectionsDir(umbrella, env string) string {
	return filepath.Join(EnvConfigDir(umbrella, env), "connections")
}

func EnvConnectionFile(umbrella, env, kind string) string {
	return filepath.Join(EnvConnectionsDir(umbrella, env), kind+".exs")
}
