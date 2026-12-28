# Cross-compile friendly: build on host arch, emit linux/$TARGETARCH binary.
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS build
ARG TARGETOS=linux
ARG TARGETARCH=arm64
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /tripmapd ./cmd/tripmapd

FROM gcr.io/distroless/static-debian12:nonroot
# Lambda extension that forwards invocations to :8080. Inert outside Lambda.
COPY --from=public.ecr.aws/awsguru/aws-lambda-adapter:1.1.0 /lambda-adapter /opt/extensions/lambda-adapter
COPY --from=build /tripmapd /tripmapd
# Real ACL (gitignored locally; must exist in build context for deploy).
COPY config/users.csv /config/users.csv
USER nonroot:nonroot
# Lambda ignores USER and runs as its own user, which cannot enter the base
# image's default workdir (/home/nonroot, mode 0700).
WORKDIR /
EXPOSE 8080
ENV ADDR=:8080
ENV USERS_FILE=/config/users.csv
ENTRYPOINT ["/tripmapd"]
