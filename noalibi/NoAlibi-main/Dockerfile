FROM golang:1.25.5-alpine AS builder

WORKDIR /app

COPY go.mod ./
COPY . .

RUN go mod tidy

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o app

FROM alpine:3.19

WORKDIR /app

COPY --from=builder /app/app .
COPY --from=builder /app/assets ./assets

ENV TZ=UTC

CMD ["./app"]
