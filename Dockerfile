# YAGPMB - YAGPDB port for Mooted. Static Go binary on a small Alpine image.
FROM golang:1.27-alpine AS build

WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/yagpmb .

FROM alpine:3.21

# CA certificates are needed for HTTPS calls to the Mooted API.
RUN apk add --no-cache ca-certificates \
    && adduser -D -H -u 10001 yagpmb \
    && mkdir -p /data \
    && chown yagpmb:yagpmb /data

COPY --from=build /out/yagpmb /usr/local/bin/yagpmb

ENV DB_PATH=/data/yagpmb.db
WORKDIR /data
USER yagpmb

# Only the named volume at /data is written (SQLite database).
VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/yagpmb"]
