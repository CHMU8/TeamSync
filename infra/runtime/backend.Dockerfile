FROM alpine:3.23
WORKDIR /app
COPY backend/teamsync /app/teamsync
RUN apk add --no-cache ca-certificates tzdata && chmod 755 /app/teamsync && mkdir -p /var/lib/teamsync/files && chown -R 10001:10001 /var/lib/teamsync
USER 10001:10001
ENV TEAMSYNC_BIND_ADDRESS=0.0.0.0
ENV TEAMSYNC_FILE_DIR=/var/lib/teamsync/files
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/app/teamsync", "health"]
EXPOSE 8080
ENTRYPOINT ["/app/teamsync"]
