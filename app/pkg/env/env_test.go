package env_test

import (
	"testing"

	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/env"
)

var envs = []struct {
	go_env string
	env    string
	isEnv  func() bool
}{
	{"test", "test", env.IsTest},
	{"development", "development", env.IsDevelopment},
	{"production", "production", env.IsProduction},
	{"anything", "production", env.IsProduction},
}

func TestIsEnvironment(t *testing.T) {
	RegisterT(t)

	for _, testCase := range envs {
		env.Config.Environment = testCase.go_env
		actual := testCase.isEnv()
		Expect(actual).IsTrue()
	}
}

func TestHasLegal(t *testing.T) {
	RegisterT(t)

	Expect(env.HasLegal()).IsTrue()
}

func TestMultiTenantDomain(t *testing.T) {
	RegisterT(t)

	env.Config.HostDomain = "test.fider.io"
	Expect(env.MultiTenantDomain()).Equals(".test.fider.io")
	env.Config.HostDomain = "dev.fider.io"
	Expect(env.MultiTenantDomain()).Equals(".dev.fider.io")
	env.Config.HostDomain = "fider.io"
	Expect(env.MultiTenantDomain()).Equals(".fider.io")
}

func TestSubdomain(t *testing.T) {
	RegisterT(t)

	Expect(env.Subdomain("demo.test.fidercdn.com")).Equals("")

	env.Config.CDN.Host = "test.fidercdn.com:3000"

	Expect(env.Subdomain("demo.test.fider.io")).Equals("demo")
	Expect(env.Subdomain("demo.test.fidercdn.com")).Equals("demo")
	Expect(env.Subdomain("test.fider.io")).Equals("")
	Expect(env.Subdomain("test.fidercdn.com")).Equals("")
	Expect(env.Subdomain("helloworld.com")).Equals("")

	env.Config.HostMode = "single"

	Expect(env.Subdomain("demo.test.fider.io")).Equals("")
	Expect(env.Subdomain("demo.test.fidercdn.com")).Equals("")
	Expect(env.Subdomain("test.fider.io")).Equals("")
	Expect(env.Subdomain("test.fidercdn.com")).Equals("")
	Expect(env.Subdomain("helloworld.com")).Equals("")
}

func TestCustomOAuthSecretApplies_SecretFromEnv(t *testing.T) {
	RegisterT(t)

	originalHostMode, originalCustom := env.Config.HostMode, env.Config.OAuth.Custom
	t.Cleanup(func() {
		env.Config.HostMode, env.Config.OAuth.Custom = originalHostMode, originalCustom
	})

	env.Config.HostMode = "single"
	env.Config.OAuth.Custom.ClientID = "custom-client-id"
	env.Config.OAuth.Custom.Secret = "env-secret"
	env.Config.OAuth.Custom.TokenURL = "https://provider/oauth/token"
	Expect(env.HasCustomOAuthSecret()).IsTrue()
	Expect(env.CustomOAuthSecretApplies("custom-client-id")).IsTrue()
	Expect(env.CustomOAuthSecretApplies("custom-client-id\n")).IsFalse()
	Expect(env.CustomOAuthSecretApplies("Custom-Client-ID")).IsFalse()
	Expect(env.CustomOAuthSecretApplies("")).IsFalse()

	env.Config.OAuth.Custom.TokenURL = ""
	Expect(env.HasCustomOAuthSecret()).IsFalse()
	Expect(env.CustomOAuthSecretApplies("custom-client-id")).IsFalse()

	env.Config.OAuth.Custom.TokenURL = "https://provider/oauth/token"
	env.Config.OAuth.Custom.Secret = ""
	Expect(env.CustomOAuthSecretApplies("custom-client-id")).IsFalse()

	env.Config.OAuth.Custom.Secret = "env-secret"
	env.Config.HostMode = "multi"
	Expect(env.HasCustomOAuthSecret()).IsFalse()
	Expect(env.CustomOAuthSecretApplies("custom-client-id")).IsFalse()
}

func TestCustomOAuthProfileURLApplies_ProfileURLSecretFromEnv(t *testing.T) {
	originalHostMode, originalCustom := env.Config.HostMode, env.Config.OAuth.Custom
	t.Cleanup(func() {
		env.Config.HostMode, env.Config.OAuth.Custom = originalHostMode, originalCustom
	})

	testCases := []struct {
		name       string
		hostMode   string
		profileURL string
		tokenURL   string
		clientID   string
		expected   bool
	}{
		{"all set, same client ID", "single", "https://provider/profile", "https://provider/oauth/token", "custom-client-id", true},
		{"variable empty", "single", "", "https://provider/oauth/token", "custom-client-id", false},
		{"other client ID", "single", "https://provider/profile", "https://provider/oauth/token", "other-client-id", false},
		{"multi host", "multi", "https://provider/profile", "https://provider/oauth/token", "custom-client-id", false},
		{"token URL empty", "single", "https://provider/profile", "", "custom-client-id", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			RegisterT(t)
			env.Config.HostMode = tc.hostMode
			env.Config.OAuth.Custom.ClientID = "custom-client-id"
			env.Config.OAuth.Custom.Secret = "env-secret"
			env.Config.OAuth.Custom.TokenURL = tc.tokenURL
			env.Config.OAuth.Custom.ProfileURL = tc.profileURL
			Expect(env.CustomOAuthProfileURLApplies(tc.clientID)).Equals(tc.expected)
		})
	}
}

func TestCustomOAuthClientIDNearMiss_SecretFromEnv(t *testing.T) {
	RegisterT(t)

	originalHostMode, originalCustom := env.Config.HostMode, env.Config.OAuth.Custom
	t.Cleanup(func() {
		env.Config.HostMode, env.Config.OAuth.Custom = originalHostMode, originalCustom
	})

	env.Config.HostMode = "single"
	env.Config.OAuth.Custom.ClientID = "custom-client-id"
	env.Config.OAuth.Custom.Secret = "env-secret"
	env.Config.OAuth.Custom.TokenURL = "https://provider/oauth/token"
	Expect(env.CustomOAuthClientIDNearMiss("custom-client-id\n")).IsTrue()
	Expect(env.CustomOAuthClientIDNearMiss(" Custom-Client-ID ")).IsTrue()
	Expect(env.CustomOAuthClientIDNearMiss("custom-client-id")).IsFalse()
	Expect(env.CustomOAuthClientIDNearMiss("other-client-id")).IsFalse()
	Expect(env.CustomOAuthClientIDNearMiss("")).IsFalse()

	env.Config.HostMode = "multi"
	Expect(env.CustomOAuthClientIDNearMiss("custom-client-id\n")).IsFalse()
}

func TestLogSqlDefaultsToFalse(t *testing.T) {
	RegisterT(t)

	// Cleanups run in reverse order, so the config is reloaded only after
	// t.Setenv has restored the original value.
	t.Cleanup(env.Reload)
	t.Setenv("LOG_SQL", "")

	env.Reload()
	Expect(env.Config.Log.Sql).IsFalse()
}

func TestReload_NormalizesBaseURL(t *testing.T) {
	RegisterT(t)

	t.Cleanup(env.Reload)
	t.Setenv("HOST_MODE", "single")
	t.Setenv("HOST_DOMAIN", "")

	for input, expected := range map[string]string{
		"https://example.com":                   "https://example.com",
		"https://example.com/":                  "https://example.com",
		"http://localhost:3000":                 "http://localhost:3000",
		"https://example.com/feedback":          "https://example.com/feedback",
		"https://example.com/feedback//":        "https://example.com/feedback",
		"https://example.com//tools///feedback": "https://example.com/tools/feedback",
		"https://example.com//evil.com":         "https://example.com/evil.com",
		"https://example.com/a/../feedback/.":   "https://example.com/feedback",
	} {
		t.Setenv("BASE_URL", input)
		env.Reload()
		Expect(env.Config.BaseURL).Equals(expected)
	}
}

func TestReload_RejectsInvalidBaseURL(t *testing.T) {
	RegisterT(t)

	t.Cleanup(env.Reload)
	t.Setenv("HOST_MODE", "single")
	t.Setenv("HOST_DOMAIN", "")

	for _, input := range []string{
		"example.com/feedback",
		"localhost:3000",
		"ftp://example.com",
		"https:///feedback",
		"https://example.com/feed%62ack",
		"https://example.com/feed back",
		`https://example.com/\evil.com`,
		"https://example.com/feedback?a=b",
		"https://example.com/feedback#a",
	} {
		t.Setenv("BASE_URL", input)
		Expect(env.Reload).Panics()
	}
}
