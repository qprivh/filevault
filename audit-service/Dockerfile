FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY audit-service ./audit-service
COPY internal ./internal

WORKDIR /app/audit-service
RUN go build -o audit-service .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/audit-service/audit-service .

EXPOSE 50054
CMD ["./audit-service"]