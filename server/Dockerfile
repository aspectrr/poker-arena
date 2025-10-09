FROM golang:1.25-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git build-base

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o pokerarena ./cmd/server

FROM alpine:3.19

WORKDIR /srv/app

RUN adduser -D -g '' poker
USER poker

COPY --from=builder /app/pokerarena /usr/local/bin/pokerarena

ENV PORT=8080
EXPOSE 8080

CMD ["pokerarena"]
