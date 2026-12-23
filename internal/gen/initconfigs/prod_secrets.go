package initconfigs

// Ports generators/add_auth/prod_secrets.ts: the keys prod needs with auth, read at boot from
// Infisical's prod environment, with how to generate each one. It lives here, not in gen/auth,
// because the README's Prod secrets section reads it and gen/auth imports this package's users.

type ProdSecret struct{ Key, Generate, Purpose string }

var AuthProdSecrets = []ProdSecret{
	{
		"API_TOKEN_SIGNING_SEED",
		"`elixir -e \"IO.puts Base.url_encode64(:crypto.strong_rand_bytes(32), padding: false)\"`",
		"Signs API access tokens (32 bytes in url-safe base64)",
	},
	{
		"OAUTH_TOKEN_KEY",
		"`openssl rand -base64 32`",
		"Encrypts stored OAuth tokens; replacing it makes them unreadable",
	},
}

// AuthSecret ports authSecret.
func AuthSecret(key string) ProdSecret {
	for _, s := range AuthProdSecrets {
		if s.Key == key {
			return s
		}
	}
	return ProdSecret{}
}
