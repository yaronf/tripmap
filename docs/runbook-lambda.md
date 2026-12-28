# Runbook: Lambda compute

`tripmapd` runs as a container image on Lambda, behind the existing CloudFront distribution. There is no idle compute cost, so there is no seasonal create/delete.

```text
tripmap.sheffer.org → CloudFront (tripmap-edge) → Lambda URL (tripmap-lambda) → S3, Parameter Store
```

- The [Lambda Web Adapter](https://github.com/awslabs/aws-lambda-web-adapter) in the image forwards requests to `tripmapd` on :8080 and streams responses (chat).
- The Lambda URL is public. `tripmapd` returns 403 unless the request carries the secret header that CloudFront adds.
- Concurrency is capped at 10, which bounds cost if someone hammers the URL.
- Secrets are Parameter Store SecureStrings under `/tripmap/secrets/`. `tripmap-deploy` is denied access to them.

## Day to day (`tripmap-deploy`)

```bash
./scripts/deploy-lambda.sh                 # build from the current commit and deploy
./scripts/deploy-lambda.sh --tag OLD_TAG   # roll back to an earlier Lambda image
aws logs tail /aws/lambda/tripmap-app --region eu-central-1 --since 1h
```

Tags starting with `manual-` predate Lambda support and do not run there.

After editing `infra/edge.yaml`: `./scripts/edge.sh deploy`.

## Secrets

Parameter Store SecureStrings in `eu-central-1`:

| Parameter | Format |
|-----------|--------|
| `/tripmap/secrets/agent-bearer` | `{"token":"..."}` |
| `/tripmap/secrets/session` | `{"secret":"..."}`; changing it signs everyone out |
| `/tripmap/secrets/openai` | `{"api_key":"sk-..."}` |
| `/tripmap/edge/origin-secret` | Plain string, 32+ characters |

To change one, put the new value in a private file and, as `yaron-admin`:

```bash
aws ssm put-parameter --region eu-central-1 --overwrite --type SecureString \
  --name /tripmap/secrets/openai --value file://new-value.json
./scripts/deploy-lambda.sh
```

`deploy-lambda.sh` builds a new image tag, which restarts the app. Running instances read secrets only at startup.

Changing `origin-secret` also needs `./scripts/edge.sh deploy`. The site returns 403 between the two steps.

## History

TripMap moved from EC2 to Lambda on 2026-12-28. The EC2 template, scripts and runbooks are in git history before that date.
