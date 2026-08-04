# syntax=docker/dockerfile:1
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/taskservice ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/emailmock ./cmd/emailmock
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=build /out/taskservice /app/taskservice
COPY --from=build /out/emailmock /app/emailmock
COPY --from=build /out/migrate /app/migrate
COPY configs/config.yaml /app/configs/config.yaml
COPY migrations /app/migrations
USER app
EXPOSE 8080
ENTRYPOINT ["/app/taskservice"]
CMD ["-config", "/app/configs/config.yaml"]
