FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY gateway ./gateway
COPY internal ./internal

WORKDIR /app/gateway
RUN go build -o gateway .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/gateway/gateway .

EXPOSE 8080
CMD ["./gateway"]