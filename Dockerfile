FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/whos-chat ./cmd/server
FROM alpine:3.21
WORKDIR /app
RUN apk add --no-cache ca-certificates
COPY --from=build /out/whos-chat /app/whos-chat
COPY web /app/web
COPY migrations /app/migrations
EXPOSE 8080
ENTRYPOINT ["/app/whos-chat"]
