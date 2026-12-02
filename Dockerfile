FROM node:22-alpine AS ui-builder
WORKDIR /ui
COPY luix-scheduler-ui/package.json luix-scheduler-ui/package-lock.json ./
RUN npm ci
COPY luix-scheduler-ui/ ./
RUN npm run build

FROM eclipse-temurin:25-jre-alpine
RUN apk add --no-cache tzdata bash
WORKDIR /app

# Tune Java 25 on musl libc for low-RSS container execution (~120-170 MB without Hibernate/JPA)
ENV JAVA_OPTS="-Xms16m -Xmx128m -XX:MaxMetaspaceSize=128m -XX:ReservedCodeCacheSize=24m -XX:MaxDirectMemorySize=16m -XX:+UseSerialGC -XX:MinHeapFreeRatio=10 -XX:MaxHeapFreeRatio=20 -XX:TieredStopAtLevel=1 -XX:+UseCompactObjectHeaders -Xss512k -XX:+ExitOnOutOfMemoryError"

COPY target/*.jar app.jar
COPY --from=ui-builder /ui/dist ./static
EXPOSE 3005

# Clear any legacy _JAVA_OPTIONS (e.g., stale G1GC/256m flags in Portainer stacks) to avoid GC conflicts
ENTRYPOINT ["sh", "-c", "unset _JAVA_OPTIONS; exec java $JAVA_OPTS -jar app.jar"]
