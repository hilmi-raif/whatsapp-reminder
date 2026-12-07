ARG GO_VERSION=1.26
FROM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} CGO_ENABLED=1 \
    go build -trimpath -ldflags="-s -w -buildid= -X main.Version=${VERSION}" -o /out/whatsapp-reminder ./cmd/api

RUN mkdir -p /out/data

FROM gcr.io/distroless/cc-debian12:nonroot
WORKDIR /app

COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo

ENV TZ=Asia/Jakarta \
    PORT=8080 \
    DB_PATH=/app/data/whatsapp-reminder.db \
    WA_LOAD_ALL_CLIENTS=false \
    HTTP_ACCESS_LOG=false

COPY --from=build --chown=nonroot:nonroot /out/whatsapp-reminder /app/whatsapp-reminder
COPY --from=build --chown=nonroot:nonroot /out/data /app/data

VOLUME ["/app/data"]
EXPOSE 8080

ENTRYPOINT ["/app/whatsapp-reminder"]
