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
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// paramFromAWS fetches a decrypted Parameter Store value by name. Overridden in tests.
var paramFromAWS = fetchParameterString

// awsConfig is shared so startup secret reads reuse credentials and connections.
var awsConfig = sync.OnceValues(func() (aws.Config, error) {
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(envOr("AWS_REGION", "eu-central-1")))
	if err != nil {
		return aws.Config{}, fmt.Errorf("aws config: %w", err)
	}
	return cfg, nil
})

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

// secretString reads the Parameter Store value named by <prefix>_SSM_PARAM. It
// returns "" when that is unset, and an error when the value cannot be read.
func secretString(prefix string) (string, error) {
	env := prefix + "_SSM_PARAM"
	name := strings.TrimSpace(os.Getenv(env))
	if name == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := paramFromAWS(ctx, name)
	if err != nil {
		return "", fmt.Errorf("%s (%s): %w", env, name, err)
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
