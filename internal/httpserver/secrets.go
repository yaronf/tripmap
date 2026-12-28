package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// secretGetter fetches a secret string by ID (Secrets Manager ARN or name, or
// Parameter Store name). Tests inject a fake; production uses the AWS SDK.
type secretGetter func(ctx context.Context, secretID string) (string, error)

// Overridden in tests.
var (
	secretsFromAWS secretGetter = fetchSecretString
	paramsFromAWS  secretGetter = fetchParameterString
)

// awsConfig is shared so startup secret reads reuse credentials and connections.
var awsConfig = sync.OnceValues(func() (aws.Config, error) {
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(envOr("AWS_REGION", "eu-central-1")))
	if err != nil {
		return aws.Config{}, fmt.Errorf("aws config: %w", err)
	}
	return cfg, nil
})

func fetchSecretString(ctx context.Context, secretID string) (string, error) {
	cfg, err := awsConfig()
	if err != nil {
		return "", err
	}
	out, err := secretsmanager.NewFromConfig(cfg).GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(secretID),
	})
	if err != nil {
		return "", err
	}
	if out.SecretString == nil {
		return "", fmt.Errorf("secret %s has no SecretString", secretID)
	}
	return *out.SecretString, nil
}

func fetchParameterString(ctx context.Context, name string) (string, error) {
	cfg, err := awsConfig()
	if err != nil {
		return "", err
	}
	out, err := ssm.NewFromConfig(cfg).GetParameter(ctx, &ssm.GetParameterInput{
		Name:           aws.String(name),
		WithDecryption: aws.Bool(true),
	})
	if err != nil {
		return "", err
	}
	if out.Parameter == nil || out.Parameter.Value == nil {
		return "", fmt.Errorf("parameter %s has no value", name)
	}
	return *out.Parameter.Value, nil
}

// secretString reads <prefix>_SSM_PARAM (Parameter Store name) or, failing
// that, <prefix>_SECRET_ARN (Secrets Manager). It returns "" when neither is
// set, and an error when a configured secret cannot be read.
func secretString(prefix string) (string, error) {
	get, env := paramsFromAWS, prefix+"_SSM_PARAM"
	id := strings.TrimSpace(os.Getenv(env))
	if id == "" {
		get, env = secretsFromAWS, prefix+"_SECRET_ARN"
		id = strings.TrimSpace(os.Getenv(env))
	}
	if id == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := get(ctx, id)
	if err != nil {
		return "", fmt.Errorf("%s (%s): %w", env, id, err)
	}
	return raw, nil
}

func jsonField(raw, key string) (string, error) {
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return "", err
	}
	return strings.TrimSpace(m[key]), nil
}
