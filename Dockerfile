FROM node:22-alpine AS ui-builder
WORKDIR /ui
COPY luix-scheduler-ui/package.json luix-scheduler-ui/package-lock.json ./
RUN npm ci
COPY luix-scheduler-ui/ ./
RUN npm run build

FROM eclipse-temurin:25-jre-alpine AS jar-extractor
WORKDIR /extract
COPY target/*.jar app.jar
# Extract fat JAR into skinny app.jar + lib/ to eliminate nested zip index buffers in native RAM
RUN java -Djarmode=tools -jar app.jar extract --destination /extracted

FROM eclipse-temurin:25-jre-alpine
RUN apk add --no-cache tzdata bash
WORKDIR /app

# Tune Java 25 on musl libc for low-RSS container execution (~100-130 MB)
ENV JAVA_OPTS="-Xms16m -Xmx96m -XX:MaxMetaspaceSize=96m -XX:ReservedCodeCacheSize=16m -XX:MaxDirectMemorySize=16m -XX:+UseSerialGC -XX:MinHeapFreeRatio=10 -XX:MaxHeapFreeRatio=20 -XX:TieredStopAtLevel=1 -XX:+UseCompactObjectHeaders -Xss256k -XX:+ExitOnOutOfMemoryError"

COPY --from=jar-extractor /extracted/ ./
COPY --from=ui-builder /ui/dist ./static
EXPOSE 3005

# Clear any legacy _JAVA_OPTIONS (e.g., stale G1GC/256m flags) to avoid GC conflicts
ENTRYPOINT ["sh", "-c", "unset _JAVA_OPTIONS; exec java $JAVA_OPTS -jar app.jar"]
