package config

import "testing"

func TestDevAuthRefusedOutsideDevelopment(t *testing.T) {
	for _, env := range []string{"production", "staging"} {
		c := Config{Env: env, AuthMode: "dev", DevAuthSecret: "0123456789abcdefXYZ"}
		if c.Validate() == nil {
			t.Errorf("dev auth accepted in %s", env)
		}
	}
	ok := Config{Env: "development", AuthMode: "dev", DevAuthSecret: "0123456789abcdefXYZ"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	if (Config{Env: "development", AuthMode: "workos"}).Validate() == nil {
		t.Error("workos mode without credentials accepted")
	}
}
