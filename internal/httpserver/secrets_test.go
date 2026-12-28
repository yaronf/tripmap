package httpserver

import (
	"context"
	"errors"
	"testing"
)

func clearSecretEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"AGENT_BEARER_TOKEN", "AGENT_BEARER_SECRET_JSON", "AGENT_BEARER_SSM_PARAM",
		"SESSION_SECRET", "HELLO_SESSION_SECRET", "SESSION_SSM_PARAM",
		"OPENAI_API_KEY", "OPENAI_SECRET_JSON", "OPENAI_SSM_PARAM",
		"ORIGIN_SECRET", "ORIGIN_SSM_PARAM",
		"DESCOPE_PROJECT_ID", "AWS_LAMBDA_FUNCTION_NAME",
	} {
		t.Setenv(k, "")
	}
}

func fakeParams(t *testing.T, get func(name string) (string, error)) {
	t.Helper()
	prev := paramFromAWS
	t.Cleanup(func() { paramFromAWS = prev })
	paramFromAWS = func(_ context.Context, name string) (string, error) { return get(name) }
}

func TestLoadConfigFromSSMParams(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AGENT_BEARER_SSM_PARAM", "/t/agent")
	t.Setenv("SESSION_SSM_PARAM", "/t/session")
	t.Setenv("ORIGIN_SSM_PARAM", "/t/origin")
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "tripmap-app")
	fakeParams(t, func(name string) (string, error) {
		return map[string]string{
			"/t/agent":   `{"token":"ssm-token"}`,
			"/t/session": `{"secret":"ssm-session"}`,
			"/t/origin":  "ssm-origin",
		}[name], nil
	})

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentBearerToken != "ssm-token" || cfg.SessionSecret != "ssm-session" || cfg.OriginSecret != "ssm-origin" {
		t.Fatalf("got %q %q %q", cfg.AgentBearerToken, cfg.SessionSecret, cfg.OriginSecret)
	}
}

func TestResolveOpenAIFromSSMParam(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("OPENAI_SSM_PARAM", "/t/openai")
	fakeParams(t, func(string) (string, error) { return `{"api_key":"sk-ssm"}`, nil })
	got, err := resolveOpenAIAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if got != "sk-ssm" {
		t.Fatalf("openai = %q", got)
	}
}

func TestLoadConfigFailsWhenConfiguredSecretUnreadable(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AGENT_BEARER_TOKEN", "x")
	t.Setenv("OPENAI_SSM_PARAM", "/t/openai")
	fakeParams(t, func(string) (string, error) { return "", errors.New("throttled") })
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected error rather than silently disabling chat")
	}
}

func TestLoadConfigRequiresOriginSecretOnLambda(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AGENT_BEARER_TOKEN", "x")
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "tripmap-app")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected error without an origin secret on Lambda")
	}
}

func TestEnvSecretsPreferOverSSM(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AGENT_BEARER_TOKEN", "env-token")
	t.Setenv("AGENT_BEARER_SSM_PARAM", "/t/agent")
	fakeParams(t, func(string) (string, error) {
		t.Error("Parameter Store should not be called when the env token is set")
		return "", nil
	})
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentBearerToken != "env-token" {
		t.Fatalf("token = %q", cfg.AgentBearerToken)
	}
}
