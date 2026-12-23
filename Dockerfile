# syntax=docker/dockerfile:1

FROM node:22-alpine AS web-builder
WORKDIR /app

RUN corepack enable

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml tsconfig.base.json ./
COPY packages/shared/package.json ./packages/shared/package.json
COPY apps/web/package.json ./apps/web/package.json

RUN pnpm install --frozen-lockfile

COPY packages/shared ./packages/shared
COPY apps/web ./apps/web

RUN pnpm --filter @live-danmu/shared build && pnpm --filter @live-danmu/web build

FROM golang:1.27-alpine AS server-builder
WORKDIR /src

COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download

COPY apps/server ./
COPY --from=web-builder /app/apps/web/dist ./webdist

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/live-danmu .

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates tzdata \
  && addgroup -S app \
  && adduser -S -G app app

WORKDIR /app
COPY --from=server-builder --chown=app:app /out/live-danmu /app/live-danmu

ENV PORT=8080 \
    AUTO_OPEN=false \
    TZ=Asia/Shanghai

USER app
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT}/api/health" >/dev/null || exit 1

ENTRYPOINT ["/app/live-danmu"]
