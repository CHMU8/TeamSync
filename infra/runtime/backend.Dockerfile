FROM eclipse-temurin:21-jre
WORKDIR /app
COPY backend/teamsync.jar /app/teamsync.jar
COPY backend/healthcheck /app/healthcheck
RUN mkdir -p /var/lib/teamsync/files && chown -R 10001:10001 /var/lib/teamsync
USER 10001:10001
ENV TEAMSYNC_BIND_ADDRESS=0.0.0.0
ENV TEAMSYNC_FILE_DIR=/var/lib/teamsync/files
HEALTHCHECK --interval=30s --timeout=5s --start-period=45s --retries=3 CMD ["java", "-cp", "/app/healthcheck", "HealthProbe"]
EXPOSE 8080
ENTRYPOINT ["java", "-jar", "/app/teamsync.jar"]
