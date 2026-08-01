# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod ./
COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/bordro-api ./cmd/bordro-api

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=build /out/bordro-api /app/bordro-api
COPY config /app/config

EXPOSE 10000
ENTRYPOINT ["/app/bordro-api"]
CMD ["-config", "/app/config/tr-2026.08.json"]
