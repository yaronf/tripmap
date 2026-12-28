#!/usr/bin/env bash
# Build/push tripmapd and deploy it to Lambda (stack tripmap-lambda).
# Does not change CloudFront; see scripts/switch-origin.sh.
#
#   ./scripts/deploy-lambda.sh
#   ./scripts/deploy-lambda.sh --tag existing-tag   # redeploy or roll back, no build
#
# Identity: tripmap-deploy. Refuses to build from uncommitted changes.
set -euo pipefail

cd "$(dirname "$0")/.."
unset HTTP_PROXY HTTPS_PROXY http_proxy https_proxy ALL_PROXY all_proxy
if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

ACCOUNT="${ACCOUNT:-077804408159}"
REGION="${REGION:-eu-central-1}"
REGISTRY="${ACCOUNT}.dkr.ecr.${REGION}.amazonaws.com"
STACK=tripmap-lambda
: "${DESCOPE_PROJECT_ID:?set it in .env; an empty value disables Google sign-in}"

TAG=""
case "${1:-}" in
  "") ;;
  --tag) TAG="${2:?--tag needs a value}" ;;
  *) echo "usage: $0 [--tag existing-tag]" >&2; exit 2 ;;
esac

aws sts get-caller-identity --query Arn --output text

if [[ -z "$TAG" ]]; then
  if [[ -n "$(git status --porcelain)" ]]; then
    echo "error: uncommitted changes; commit before deploying" >&2
    git status --short >&2
    exit 1
  fi
  TAG="git-$(git rev-parse --short=12 HEAD)-$(date +%Y%m%d%H%M%S)"
  aws ecr get-login-password --region "$REGION" | docker login --username AWS --password-stdin "$REGISTRY"
  # Lambda rejects images that carry provenance or SBOM attestations.
  docker build --platform linux/arm64 --build-arg TARGETARCH=arm64 \
    --provenance=false --sbom=false -t "$REGISTRY/tripmapd:$TAG" .
  docker push "$REGISTRY/tripmapd:$TAG"
fi

PARAMS=("ImageTag=$TAG" "DescopeProjectID=$DESCOPE_PROJECT_ID")
if [[ -n "${GOOGLE_SITE_VERIFICATION:-}" ]]; then
  PARAMS+=("GoogleSiteVerification=$GOOGLE_SITE_VERIFICATION")
fi
aws cloudformation deploy --region "$REGION" --stack-name "$STACK" \
  --template-file infra/lambda.yaml --capabilities CAPABILITY_NAMED_IAM \
  --no-fail-on-empty-changeset --parameter-overrides "${PARAMS[@]}"

./scripts/switch-origin.sh check
echo "DONE tag=$TAG"
