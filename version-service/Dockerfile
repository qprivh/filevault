FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY internal ./internal
COPY version-service ./version-service

WORKDIR /app/version-service
RUN go build -o version-service .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/version-service/version-service .

EXPOSE 50053
CMD ["./version-service"]