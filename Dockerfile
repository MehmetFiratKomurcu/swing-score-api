# Build
FROM golang:1.22-alpine AS builder
WORKDIR /src

RUN apk add --no-cache ca-certificates git

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Run
FROM alpine:3.20
RUN apk add --no-cache ca-certificates \
    && adduser -D -u 65532 -g app app

COPY --from=builder /out/api /usr/local/bin/api
COPY --from=builder /src/migrations /migrations

USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
