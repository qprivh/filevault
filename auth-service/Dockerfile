FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY internal ./internal
COPY auth-service ./auth-service

WORKDIR /app/auth-service
RUN go build -o auth-service .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/auth-service/auth-service .

EXPOSE 50051
CMD ["./auth-service"]