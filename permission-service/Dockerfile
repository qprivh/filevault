FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY internal ./internal
COPY permission-service ./permission-service

WORKDIR /app/permission-service
RUN go build -o permission-service .

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/permission-service/permission-service .

EXPOSE 50056
CMD ["./permission-service"]