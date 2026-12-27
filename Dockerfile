FROM node:22-alpine AS ui-builder
WORKDIR /ui
COPY luix-scheduler-ui/package.json luix-scheduler-ui/package-lock.json ./
RUN npm ci
COPY luix-scheduler-ui/ ./
RUN npm run build

FROM golang:1.27-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY migrations.go ./
COPY cmd/ ./cmd/
COPY db/ ./db/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/luix-scheduler ./cmd/scheduler

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=go-builder /out/luix-scheduler /app/luix-scheduler
COPY --from=ui-builder /ui/dist /app/static

ENV SERVER_PORT=3005 \
    STATIC_DIR=/app/static \
    APP_ENV=prod \
    GOMEMLIMIT=64MiB

USER 1000:1000
EXPOSE 3005

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${SERVER_PORT}/health" || exit 1

ENTRYPOINT ["/app/luix-scheduler"]
