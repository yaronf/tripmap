package httpserver

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config is runtime configuration for tripmapd.
type Config struct {
	Addr                   string
	AgentBearerToken       string
	PublicBaseURL          string
	ItinerariesBucket      string
	CommentsBucket         string
	AWSRegion              string
	MaxYAMLBytes           int64
	OSRMBaseURL            string
	RouteMode              string // straight | osrm
	DescopeProjectID       string
	SessionSecret          string
	AllowedEmails          []string // lowercase sign-in ACL (email only)
	AllowedSubs            []string // unused in v1; kept for CSV compat
	OpenAIAPIKey           string
	OpenAIModel            string
	ChatAllowedEmails      []string // lowercase; subset allowed to chat
	ChatAllowedSubs        []string // unused for chat ACL in v1
	ContactEmail           string   // privacy / legal contact (CONTACT_EMAIL)
	GoogleSiteVerification string   // Search Console HTML tag (GOOGLE_SITE_VERIFICATION)
	OriginSecret           string   // when set, requests must carry it in originSecretHeader
}

// LoadConfig reads configuration from the environment.
func LoadConfig() (Config, error) {
	cfg := Config{
		Addr:                   envOr("ADDR", ":8080"),
		PublicBaseURL:          strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/"),
		ItinerariesBucket:      os.Getenv("ITINERARIES_BUCKET"),
		CommentsBucket:         os.Getenv("COMMENTS_BUCKET"),
		AWSRegion:              envOr("AWS_REGION", "eu-central-1"),
		MaxYAMLBytes:           512 * 1024,
		OSRMBaseURL:            strings.TrimRight(os.Getenv("OSRM_BASE_URL"), "/"),
		RouteMode:              envOr("ROUTE_MODE", "osrm"),
		DescopeProjectID:       strings.TrimSpace(os.Getenv("DESCOPE_PROJECT_ID")),
		OpenAIModel:            envOr("OPENAI_MODEL", "gpt-6.1-terra"),
		ContactEmail:           strings.TrimSpace(os.Getenv("CONTACT_EMAIL")),
		GoogleSiteVerification: strings.TrimSpace(os.Getenv("GOOGLE_SITE_VERIFICATION")),
	}
	if v := os.Getenv("MAX_YAML_BYTES"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("MAX_YAML_BYTES: %w", err)
		}
		cfg.MaxYAMLBytes = n
	}

	var err error
	if cfg.AgentBearerToken, err = resolveAgentToken(); err != nil {
		return Config{}, err
	}
	if cfg.SessionSecret, err = resolveSessionSecret(); err != nil {
		return Config{}, err
	}
	if cfg.OpenAIAPIKey, err = resolveOpenAIAPIKey(); err != nil {
		return Config{}, err
	}
	if cfg.OriginSecret, err = resolveOriginSecret(); err != nil {
		return Config{}, err
	}
	// The Lambda function URL is public, so refuse to run there without the check.
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" && cfg.OriginSecret == "" {
		return Config{}, fmt.Errorf("ORIGIN_SECRET or ORIGIN_SSM_PARAM required on Lambda")
	}

	if cfg.DescopeProjectID != "" && cfg.SessionSecret == "" {
		return Config{}, fmt.Errorf("SESSION_SECRET required when DESCOPE_PROJECT_ID is set")
	}
	if cfg.DescopeProjectID != "" {
		path := resolveUsersPath()
		users, err := loadUsersFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("users file %s: %w", path, err)
		}
		cfg.AllowedEmails = users.LoginEmails
		cfg.AllowedSubs = users.LoginSubs
		if len(cfg.AllowedEmails) == 0 {
			return Config{}, fmt.Errorf("users file %s has no sign-in email rows", path)
		}
		cfg.ChatAllowedEmails = users.ChatEmails
		cfg.ChatAllowedSubs = users.ChatSubs
	}
	if cfg.OpenAIAPIKey != "" {
		if cfg.DescopeProjectID == "" {
			path := resolveUsersPath()
			users, err := loadUsersFile(path)
			if err != nil {
				return Config{}, fmt.Errorf("users file %s: %w", path, err)
			}
			cfg.ChatAllowedEmails = users.ChatEmails
			cfg.ChatAllowedSubs = users.ChatSubs
		}
		if len(cfg.ChatAllowedEmails) == 0 && len(cfg.ChatAllowedSubs) == 0 {
			return Config{}, fmt.Errorf("users file %s has no chat=yes rows (required when OpenAI is configured)", resolveUsersPath())
		}
	}
	return cfg, nil
}

func resolveSessionSecret() (string, error) {
	if s := strings.TrimSpace(os.Getenv("SESSION_SECRET")); s != "" {
		return s, nil
	}
	if s := strings.TrimSpace(os.Getenv("HELLO_SESSION_SECRET")); s != "" {
		return s, nil
	}
	raw, err := secretString("SESSION")
	if err != nil {
		return "", err
	}
	// Full JSON {"secret":"..."} or a bare string both work.
	if v, err := jsonField(raw, "secret"); err == nil && v != "" {
		return v, nil
	}
	return strings.TrimSpace(raw), nil
}

func resolveOpenAIAPIKey() (string, error) {
	if k := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); k != "" {
		return k, nil
	}
	if raw := strings.TrimSpace(os.Getenv("OPENAI_SECRET_JSON")); raw != "" {
		if k, err := jsonField(raw, "api_key"); err == nil && k != "" {
			return k, nil
		}
	}
	raw, err := secretString("OPENAI")
	if err != nil || raw == "" {
		return "", err
	}
	k, err := jsonField(raw, "api_key")
	if err != nil || k == "" {
		return "", fmt.Errorf("OpenAI secret must be JSON with an api_key field")
	}
	return k, nil
}

func resolveOriginSecret() (string, error) {
	if s := strings.TrimSpace(os.Getenv("ORIGIN_SECRET")); s != "" {
		return s, nil
	}
	raw, err := secretString("ORIGIN")
	return strings.TrimSpace(raw), err
}

func resolveAgentToken() (string, error) {
	if t := strings.TrimSpace(os.Getenv("AGENT_BEARER_TOKEN")); t != "" {
		return t, nil
	}
	if raw := strings.TrimSpace(os.Getenv("AGENT_BEARER_SECRET_JSON")); raw != "" {
		t, err := jsonField(raw, "token")
		if err != nil {
			return "", fmt.Errorf("AGENT_BEARER_SECRET_JSON: %w", err)
		}
		if t != "" {
			return t, nil
		}
		return "", fmt.Errorf("AGENT_BEARER_SECRET_JSON missing token key")
	}
	raw, err := secretString("AGENT_BEARER")
	if err != nil {
		return "", err
	}
	if raw == "" {
		return "", fmt.Errorf("set AGENT_BEARER_TOKEN, AGENT_BEARER_SECRET_JSON, AGENT_BEARER_SSM_PARAM, or AGENT_BEARER_SECRET_ARN")
	}
	t, err := jsonField(raw, "token")
	if err != nil {
		return "", fmt.Errorf("agent bearer secret: %w", err)
	}
	if t == "" {
		return "", fmt.Errorf("agent bearer secret missing token key")
	}
	return t, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
