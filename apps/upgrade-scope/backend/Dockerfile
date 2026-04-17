FROM node:22-alpine AS frontend-build

WORKDIR /src/frontend

COPY apps/upgrade-scope/frontend/package.json apps/upgrade-scope/frontend/package-lock.json ./
RUN npm ci

COPY apps/upgrade-scope/frontend/. .
RUN npm run build

FROM golang:1.24-alpine AS build

WORKDIR /src/backend

COPY apps/upgrade-scope/backend/go.mod apps/upgrade-scope/backend/go.sum ./
RUN go mod download

COPY apps/upgrade-scope/backend/. .

ARG TARGETOS=linux
ARG TARGETARCH=amd64

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
  go build -trimpath -ldflags="-s -w" -o /out/upgrade-scope-api ./cmd/api

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
  go build -trimpath -ldflags="-s -w" -o /out/upgrade-scope-poller ./cmd/poller

FROM alpine:3.21

RUN apk add --no-cache ca-certificates git

WORKDIR /app

COPY --from=build /out/upgrade-scope-api /usr/local/bin/upgrade-scope-api
COPY --from=build /out/upgrade-scope-poller /usr/local/bin/upgrade-scope-poller
COPY --from=frontend-build /src/frontend/dist ./frontend/dist
COPY apps/upgrade-scope/backend/migrations ./migrations

ENV STATIC_DIR=/app/frontend/dist

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/upgrade-scope-api"]
