# syntax=docker/dockerfile:1
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/taskservice ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/emailmock ./cmd/emailmock

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=build /out/taskservice /app/taskservice
COPY --from=build /out/emailmock /app/emailmock
COPY configs/config.yaml /app/configs/config.yaml
USER app
EXPOSE 8080
ENTRYPOINT ["/app/taskservice"]
CMD ["-config", "/app/configs/config.yaml"]
