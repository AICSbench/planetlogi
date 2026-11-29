package config

import "testing"

func TestServerRejectsBillingUntilReady(t *testing.T) {
	for _, env := range []string{"development", "production"} {
		cfg := Config{AppEnv: env, BillingEnabled: true, JWTAccessSecret: "access", JWTRefreshSecret: "refresh"}
		if err := cfg.ValidateForServer(); err == nil {
			t.Fatalf("%s server accepted billing while payment endpoints are disabled", env)
		}
		cfg.BillingEnabled = false
		if err := cfg.ValidateForServer(); err != nil {
			t.Fatalf("%s server rejected billing disabled: %v", env, err)
		}
	}
}
