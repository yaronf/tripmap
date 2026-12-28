#!/usr/bin/env bash
# Copy tripmap secrets from Secrets Manager to free Parameter Store SecureStrings
# and create the CloudFront origin secret. Run as yaron-admin.
#
# Never prints secret values. Safe to re-run: it leaves matching parameters alone
# and stops if one differs. The Secrets Manager originals are not touched.
set -euo pipefail

export AWS_REGION="${REGION:-eu-central-1}" AWS_DEFAULT_REGION="${REGION:-eu-central-1}"
umask 077
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

read_param() { # name outfile; returns 1 only when the parameter does not exist
  if aws ssm get-parameter --name "$1" --with-decryption --output json >"$TMP/param.json" 2>"$TMP/err"; then
    # Pipe into jq: the Snap build cannot open files in /tmp.
    cat "$TMP/param.json" | jq -j .Parameter.Value >"$2"
  elif grep -q ParameterNotFound "$TMP/err"; then
    return 1
  else
    cat "$TMP/err" >&2
    exit 1
  fi
}

put_param() { # name infile description
  aws ssm put-parameter --name "$1" --type SecureString --description "$3" \
    --value "file://$2" --tags Key=Project,Value=tripmap >/dev/null
}

copy() { # secret-id parameter-name json-key
  aws secretsmanager get-secret-value --secret-id "$1" --output json | jq -j .SecretString >"$TMP/src"
  cat "$TMP/src" | jq -e --arg k "$3" '.[$k] | type == "string" and length > 0' >/dev/null \
    || { echo "error: $1 has no \"$3\" field" >&2; exit 1; }
  if ! read_param "$2" "$TMP/dst"; then
    put_param "$2" "$TMP/src" "Copied from Secrets Manager $1"
    read_param "$2" "$TMP/dst" || { echo "error: $2 missing after write" >&2; exit 1; }
  fi
  cmp -s "$TMP/src" "$TMP/dst" || { echo "error: $2 differs from $1; resolve by hand" >&2; exit 1; }
  echo "ok $1 -> $2"
}

copy tripmap/agent-bearer  /tripmap/secrets/agent-bearer token
copy tripmap/hello-session /tripmap/secrets/session      secret
copy tripmap/openai        /tripmap/secrets/openai       api_key

ORIGIN=/tripmap/edge/origin-secret
if ! read_param "$ORIGIN" "$TMP/dst"; then
  openssl rand -hex 32 | tr -d '\n' >"$TMP/src"
  put_param "$ORIGIN" "$TMP/src" "CloudFront to Lambda shared header"
fi
echo "ok $ORIGIN"
