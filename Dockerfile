# Single-stage build using golang:1.23-alpine
FROM golang:1.24-alpine AS builder

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /build/bot ./cmd/bot

# Runtime stage - reuse same base
FROM golang:1.24-alpine

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app
COPY --from=builder /build/bot /app/bot
RUN mkdir -p /app/data

VOLUME ["/app/data"]
ENTRYPOINT ["/app/bot"]
