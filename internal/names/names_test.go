package names

import "testing"

func TestCamelize(t *testing.T) {
	cases := map[string]string{"order_items": "OrderItems", "my_app_auth_db": "MyAppAuthDb", "auth": "Auth", "v2_api": "V2Api", "": ""}
	for in, want := range cases {
		if got := Camelize(in); got != want {
			t.Errorf("Camelize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCamelToSnake(t *testing.T) {
	cases := map[string]string{"OrderItems": "order_items", "MyApp": "my_app", "User": "user", "V2Api": "v2_api", "": ""}
	for in, want := range cases {
		if got := CamelToSnake(in); got != want {
			t.Errorf("CamelToSnake(%q) = %q, want %q", in, got, want)
		}
	}
}
