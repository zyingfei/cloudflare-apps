FROM node:22-alpine AS frontend-build

WORKDIR /src/frontend

COPY apps/context-index/frontend/package.json apps/context-index/frontend/package-lock.json ./
RUN npm ci

COPY apps/context-index/frontend/. .
RUN npm run build

FROM golang:1.24-alpine AS build

WORKDIR /src/backend

COPY apps/context-index/backend/go.mod apps/context-index/backend/go.sum ./
RUN go mod download

COPY apps/context-index/backend/. .

ARG TARGETOS=linux
ARG TARGETARCH=amd64

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
  go build -trimpath -ldflags="-s -w" -o /out/context-index-api ./cmd/api

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
  go build -trimpath -ldflags="-s -w" -o /out/context-index-poller ./cmd/poller

FROM alpine:3.21

RUN apk add --no-cache ca-certificates git

WORKDIR /app

COPY --from=build /out/context-index-api /usr/local/bin/context-index-api
COPY --from=build /out/context-index-poller /usr/local/bin/context-index-poller
COPY --from=frontend-build /src/frontend/dist ./frontend/dist
COPY apps/context-index/backend/migrations ./migrations

ENV STATIC_DIR=/app/frontend/dist

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/context-index-api"]
