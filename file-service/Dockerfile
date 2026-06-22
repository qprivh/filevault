FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY internal ./internal
COPY file-service ./file-service

WORKDIR /app/file-service
RUN go build -o file-service .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/file-service/file-service .

EXPOSE 50052
CMD ["./file-service"]