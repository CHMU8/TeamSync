FROM eclipse-temurin:21-jdk AS build
WORKDIR /src
COPY backend/ ./
RUN chmod +x mvnw && ./mvnw --batch-mode --no-transfer-progress -DskipTests package

FROM eclipse-temurin:21-jre
WORKDIR /app
COPY --from=build /src/target/teamsync-server-0.1.0-SNAPSHOT.jar /app/teamsync.jar
USER 10001:10001
ENV TEAMSYNC_BIND_ADDRESS=0.0.0.0
EXPOSE 8080
ENTRYPOINT ["java", "-jar", "/app/teamsync.jar"]
