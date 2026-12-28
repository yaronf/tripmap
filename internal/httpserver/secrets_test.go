package httpserver

import (
	"context"
	"errors"
	"testing"
)

func TestLoadConfigFromSecretARNs(t *testing.T) {
	t.Setenv("AGENT_BEARER_TOKEN", "")
	t.Setenv("AGENT_BEARER_SECRET_JSON", "")
	t.Setenv("AGENT_BEARER_SECRET_ARN", "arn:aws:secretsmanager:eu-central-1:123:secret:agent")
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("HELLO_SESSION_SECRET", "")
	t.Setenv("SESSION_SECRET_ARN", "arn:aws:secretsmanager:eu-central-1:123:secret:session")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_SECRET_JSON", "")
	t.Setenv("OPENAI_SECRET_ARN", "")
	t.Setenv("DESCOPE_PROJECT_ID", "")

	prev := secretsFromAWS
	t.Cleanup(func() { secretsFromAWS = prev })
	secretsFromAWS = func(_ context.Context, secretID string) (string, error) {
		switch secretID {
		case "arn:aws:secretsmanager:eu-central-1:123:secret:agent":
			return `{"token":"arn-token"}`, nil
		case "arn:aws:secretsmanager:eu-central-1:123:secret:session":
			return `{"secret":"arn-session"}`, nil
		default:
			return "", errors.New("unknown secret")
		}
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentBearerToken != "arn-token" {
		t.Fatalf("token = %q", cfg.AgentBearerToken)
	}
	if cfg.SessionSecret != "arn-session" {
		t.Fatalf("session = %q", cfg.SessionSecret)
	}
}

func TestResolveOpenAIFromARN(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_SECRET_JSON", "")
	t.Setenv("OPENAI_SECRET_ARN", "arn:aws:secretsmanager:eu-central-1:123:secret:openai")

	prev := secretsFromAWS
	t.Cleanup(func() { secretsFromAWS = prev })
	secretsFromAWS = func(_ context.Context, secretID string) (string, error) {
		if secretID == "arn:aws:secretsmanager:eu-central-1:123:secret:openai" {
			return `{"api_key":"sk-arn"}`, nil
		}
		return "", errors.New("unknown secret")
	}

	got, err := resolveOpenAIAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if got != "sk-arn" {
		t.Fatalf("openai = %q", got)
	}
}

func clearSecretEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"AGENT_BEARER_TOKEN", "AGENT_BEARER_SECRET_JSON", "AGENT_BEARER_SECRET_ARN", "AGENT_BEARER_SSM_PARAM",
		"SESSION_SECRET", "HELLO_SESSION_SECRET", "SESSION_SECRET_ARN", "SESSION_SSM_PARAM",
		"OPENAI_API_KEY", "OPENAI_SECRET_JSON", "OPENAI_SECRET_ARN", "OPENAI_SSM_PARAM",
		"ORIGIN_SECRET", "ORIGIN_SECRET_ARN", "ORIGIN_SSM_PARAM",
		"DESCOPE_PROJECT_ID", "AWS_LAMBDA_FUNCTION_NAME",
	} {
		t.Setenv(k, "")
	}
}

func TestLoadConfigPrefersSSMParams(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AGENT_BEARER_SSM_PARAM", "/t/agent")
	t.Setenv("AGENT_BEARER_SECRET_ARN", "arn:unused")
	t.Setenv("SESSION_SSM_PARAM", "/t/session")
	t.Setenv("ORIGIN_SSM_PARAM", "/t/origin")
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "tripmap-app")

	prevS, prevP := secretsFromAWS, paramsFromAWS
	t.Cleanup(func() { secretsFromAWS, paramsFromAWS = prevS, prevP })
	secretsFromAWS = func(context.Context, string) (string, error) {
		return "", errors.New("Secrets Manager should not be called")
	}
	paramsFromAWS = func(_ context.Context, name string) (string, error) {
		return map[string]string{
			"/t/agent":   `{"token":"ssm-token"}`,
			"/t/session": `{"secret":"ssm-session"}`,
			"/t/origin":  "ssm-origin",
		}[name], nil
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentBearerToken != "ssm-token" || cfg.SessionSecret != "ssm-session" || cfg.OriginSecret != "ssm-origin" {
		t.Fatalf("got %q %q %q", cfg.AgentBearerToken, cfg.SessionSecret, cfg.OriginSecret)
	}
}

func TestLoadConfigFailsWhenConfiguredSecretUnreadable(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AGENT_BEARER_TOKEN", "x")
	t.Setenv("OPENAI_SSM_PARAM", "/t/openai")
	prev := paramsFromAWS
	t.Cleanup(func() { paramsFromAWS = prev })
	paramsFromAWS = func(context.Context, string) (string, error) { return "", errors.New("throttled") }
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

func TestEnvSecretsPreferOverARN(t *testing.T) {
	t.Setenv("AGENT_BEARER_TOKEN", "env-token")
	t.Setenv("AGENT_BEARER_SECRET_ARN", "arn:aws:secretsmanager:eu-central-1:123:secret:agent")
	t.Setenv("DESCOPE_PROJECT_ID", "")
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_SECRET_JSON", "")
	t.Setenv("OPENAI_SECRET_ARN", "")

	prev := secretsFromAWS
	t.Cleanup(func() { secretsFromAWS = prev })
	called := false
	secretsFromAWS = func(context.Context, string) (string, error) {
		called = true
		return `{"token":"arn-token"}`, nil
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentBearerToken != "env-token" {
		t.Fatalf("token = %q", cfg.AgentBearerToken)
	}
	if called {
		t.Fatal("expected ARN fetch to be skipped when env token is set")
	}
}
