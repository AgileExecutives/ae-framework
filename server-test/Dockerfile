FROM golang:1.26-bookworm AS build

WORKDIR /src

COPY . .

RUN apt-get update \
    && apt-get install -y --no-install-recommends build-essential ca-certificates \
    && rm -rf /var/lib/apt/lists/*

RUN cd server-test && go build -o /out/server-test-bin .

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app/server-test

COPY --from=build /src /app
COPY --from=build /out/server-test-bin /app/server-test/server-test-bin

ENV SERVER_ADDR=:8080
ENV PORT=8080
ENV USE_IN_MEMORY_DB=true
ENV MOCK_EMAIL=true
ENV RATE_LIMIT_ENABLED=false
ENV FEATURE_EMAIL_VERIFICATION=false

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD curl --fail http://127.0.0.1:8080/api/v1/health || exit 1

CMD ["./server-test-bin"]
