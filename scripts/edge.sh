#!/usr/bin/env bash
# CloudFront (tripmap.sheffer.org) in front of the Lambda function URL.
#
#   ./scripts/edge.sh check    # test Lambda directly; changes nothing
#   ./scripts/edge.sh deploy   # check, then deploy infra/edge.yaml
#
# Deploy after editing infra/edge.yaml, rotating the origin secret, or
# recreating the tripmap-lambda stack (its URL changes).
set -euo pipefail

cd "$(dirname "$0")/.."
export AWS_REGION="${REGION:-eu-central-1}" AWS_DEFAULT_REGION="${REGION:-eu-central-1}"
umask 077
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

lambda_host() {
  aws cloudformation describe-stacks --stack-name tripmap-lambda \
    --query "Stacks[0].Outputs[?OutputKey=='OriginHost'].OutputValue | [0]" --output text
}

# The secret goes through files so it never appears in process arguments.
load_secret() {
  aws ssm get-parameter --name /tripmap/edge/origin-secret --with-decryption \
    --query Parameter.Value --output text | tr -d '\n' >"$TMP/secret"
  { printf 'X-Tripmap-Origin-Secret: '; cat "$TMP/secret"; echo; } >"$TMP/header"
}

check_lambda() {
  local host body code
  host="$(lambda_host)"
  load_secret
  body="$(curl -sS -m 30 -H @"$TMP/header" "https://$host/health")"
  jq -e '.status == "ok"' <<<"$body" >/dev/null 2>&1 \
    || { echo "error: Lambda /health returned: ${body:0:300}" >&2; exit 1; }
  code="$(curl -sS -m 30 -o /dev/null -w '%{http_code}' "https://$host/health")"
  [[ "$code" == 403 ]] || { echo "error: direct request got $code, want 403" >&2; exit 1; }
  echo "ok $host: healthy, and rejects direct requests"
}

case "${1:-}" in
  check) check_lambda ;;
  deploy)
    check_lambda
    # Pipe into jq: the Snap build cannot open files in /tmp.
    cat "$TMP/secret" | jq -Rs --arg host "$(lambda_host)" \
      '["OriginDomainName=" + $host, "OriginSecret=" + .]' >"$TMP/params.json"
    aws cloudformation deploy --stack-name tripmap-edge --template-file infra/edge.yaml \
      --no-fail-on-empty-changeset --parameter-overrides "file://$TMP/params.json"
    curl -fsS -m 30 https://tripmap.sheffer.org/health | jq -e '.status == "ok"' >/dev/null
    echo "ok https://tripmap.sheffer.org/health"
    ;;
  *) echo "usage: $0 check|deploy" >&2; exit 2 ;;
esac
