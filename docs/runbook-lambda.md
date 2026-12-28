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

Changing a secret: update the parameter as `yaron-admin`, then run `deploy-lambda.sh`. Running instances read secrets only at startup.

## Migration from EC2

EC2 keeps serving traffic until step 3, and stays available as a fallback until step 5.

### 1. One-time setup (`yaron-admin`)

```bash
./scripts/migrate-secrets-to-ssm.sh

aws cloudformation deploy --region eu-central-1 --stack-name tripmap-data \
  --template-file infra/data.yaml
aws cloudformation deploy --region eu-central-1 --stack-name tripmap-deploy-iam \
  --template-file infra/deploy-iam.yaml --capabilities CAPABILITY_NAMED_IAM
```

The data stack update lets Lambda pull the image and keeps only the 20 newest images in ECR.

### 2. Deploy Lambda next to EC2 (`tripmap-deploy`)

```bash
./scripts/deploy-lambda.sh
```

This ends with a direct health check. The public site still uses EC2.

### 3. Switch CloudFront

```bash
./scripts/switch-origin.sh lambda
```

### 4. Check

- [ ] Google sign-in, trip map and icons, on desktop and Android
- [ ] Notes and comments save
- [ ] Chat streams its reply and can edit a trip
- [ ] MCP client lists trips and makes a small edit
- [ ] First load after about 15 idle minutes is acceptable

To go back: `./scripts/switch-origin.sh ec2`. Trip data is in S3 either way, so edits carry over.

### 5. Remove EC2 and Secrets Manager

Do this after a few days without problems. It ends the EC2 fallback.

1. Delete the server (`tripmap-deploy`):
   ```bash
   aws cloudformation delete-stack --region eu-central-1 --stack-name tripmap-compute
   aws cloudformation wait stack-delete-complete --region eu-central-1 --stack-name tripmap-compute
   ```
2. Delete the GoDaddy `tripmap-origin` A record. AWS can give the released IP address to someone else.
3. Remove `AgentBearerSecret`, `HelloSessionSecret`, the `OpenAISecretArn` parameter and their outputs from `infra/data.yaml`, then deploy it as `yaron-admin`. This must follow step 1, because the EC2 stack imports those outputs.
4. Delete `tripmap/openai` from Secrets Manager (`yaron-admin`). It was created outside CloudFormation.
5. Remove `infra/compute.yaml`, `scripts/deploy-compute.sh`, the EC2 runbooks, the EC2 statements in `infra/deploy-iam.yaml` and the Secrets Manager code in `internal/httpserver/secrets.go`.
