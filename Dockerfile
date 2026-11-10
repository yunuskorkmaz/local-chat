FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.20
# Web Push için dışarıya TLS ile bağlanılır
RUN apk add --no-cache ca-certificates
COPY --from=builder /out/server /server
COPY web /web
WORKDIR /
ENV DATA_DIR=/data
EXPOSE 8080
ENTRYPOINT ["/server"]
