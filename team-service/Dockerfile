FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY internal ./internal
COPY team-service ./team-service

WORKDIR /app/team-service
RUN go build -o team-service .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/team-service/team-service .

EXPOSE 50055
CMD ["./team-service"]