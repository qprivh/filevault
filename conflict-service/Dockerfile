FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY internal ./internal
COPY conflict-service ./conflict-service

WORKDIR /app/conflict-service
RUN go build -o conflict-service .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/conflict-service/conflict-service .

EXPOSE 50057
CMD ["./conflict-service"]