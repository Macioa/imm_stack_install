package phoenix

import "testing"

func TestAuthPlug(t *testing.T) {
	got := authPlug([]string{"admin", "billing:read"}, "BillingWeb.Plugs.ApiAuth")
	want := "plug BillingWeb.Plugs.ApiAuth\nplug AuthWeb.Plugs.RequireAccess, [:admin, :\"billing:read\"]\n\n@doc false\ndef __auth_tags__, do: [\"admin\",\"billing:read\"]\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	if authPlug(nil, "") != "" {
		t.Fatal("no tags should add nothing")
	}
}

func TestSchemaDoc(t *testing.T) {
	got := schemaDoc("defmodule MyApp.Order do\n  use Ecto.Schema\nend\n")
	want := "defmodule MyApp.Order do\n  @moduledoc \"\"\"\n  The MyApp.Order Ecto schema and its changeset.\n\n  ## Examples\n\n      MyApp.Order.changeset(%MyApp.Order{}, attrs)\n  \"\"\"\n  use Ecto.Schema\nend\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
}
