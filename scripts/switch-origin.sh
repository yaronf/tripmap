#!/usr/bin/env bash
# Choose what CloudFront (tripmap.sheffer.org) sends requests to.
#
#   ./scripts/switch-origin.sh check    # test Lambda directly; changes nothing
#   ./scripts/switch-origin.sh lambda   # check, then switch CloudFront to Lambda
#   ./scripts/switch-origin.sh ec2      # switch back to EC2
set -euo pipefail

cd "$(dirname "$0")/.."
export AWS_REGION="${REGION:-eu-central-1}" AWS_DEFAULT_REGION="${REGION:-eu-central-1}"
EC2_ORIGIN="${EC2_ORIGIN:-tripmap-origin.sheffer.org}"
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

deploy_edge() { # params-json-file
  aws cloudformation deploy --stack-name tripmap-edge --template-file infra/edge.yaml \
    --no-fail-on-empty-changeset --parameter-overrides "file://$1"
  curl -fsS -m 30 https://tripmap.sheffer.org/health | jq -e '.status == "ok"' >/dev/null
  echo "ok https://tripmap.sheffer.org/health"
}

case "${1:-}" in
  check) check_lambda ;;
  lambda)
    check_lambda
    # Pipe into jq: the Snap build cannot open files in /tmp.
    cat "$TMP/secret" | jq -Rs --arg host "$(lambda_host)" \
      '["OriginDomainName=" + $host, "OriginProtocol=https-only", "OriginSecret=" + .]' >"$TMP/params.json"
    deploy_edge "$TMP/params.json"
    ;;
  ec2)
    jq -n --arg host "$EC2_ORIGIN" \
      '["OriginDomainName=" + $host, "OriginProtocol=http-only", "OriginSecret="]' >"$TMP/params.json"
    deploy_edge "$TMP/params.json"
    ;;
  *) echo "usage: $0 check|lambda|ec2" >&2; exit 2 ;;
esac
