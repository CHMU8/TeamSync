FROM golang:1.27.1-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /teamsync ./cmd/teamsync

FROM alpine:3.23
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata && mkdir -p /var/lib/teamsync/files && chown -R 10001:10001 /var/lib/teamsync
COPY --from=build /teamsync /app/teamsync
USER 10001:10001
ENV TEAMSYNC_BIND_ADDRESS=0.0.0.0
ENV TEAMSYNC_FILE_DIR=/var/lib/teamsync/files
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/app/teamsync", "health"]
ENTRYPOINT ["/app/teamsync"]
