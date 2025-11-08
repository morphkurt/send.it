# Stage 1: Build
FROM golang:1.23-alpine AS builder
WORKDIR /app

# Install dependencies for building
RUN apk add --no-cache git ca-certificates

# Copy code
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build the binary
RUN go build -o sendit main.go

# Stage 2: Minimal image
FROM alpine:3.18
WORKDIR /app
RUN apk add --no-cache ca-certificates

COPY --from=builder /app/sendit .

EXPOSE 8080
ENTRYPOINT ["./sendit"]

