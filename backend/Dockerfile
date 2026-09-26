FROM eclipse-temurin:21-jdk AS build
WORKDIR /src
COPY backend/ ./
COPY infra/HealthProbe.java ./HealthProbe.java
RUN chmod +x mvnw && ./mvnw --batch-mode --no-transfer-progress -DskipTests package
RUN mkdir /healthcheck && javac --release 21 -d /healthcheck HealthProbe.java

FROM eclipse-temurin:21-jre
WORKDIR /app
COPY --from=build /src/target/teamsync-server-0.1.0-SNAPSHOT.jar /app/teamsync.jar
COPY --from=build /healthcheck /app/healthcheck
RUN mkdir -p /var/lib/teamsync/files && chown -R 10001:10001 /var/lib/teamsync
USER 10001:10001
ENV TEAMSYNC_BIND_ADDRESS=0.0.0.0
ENV TEAMSYNC_FILE_DIR=/var/lib/teamsync/files
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=45s --retries=3 CMD ["java", "-cp", "/app/healthcheck", "HealthProbe"]
ENTRYPOINT ["java", "-jar", "/app/teamsync.jar"]
