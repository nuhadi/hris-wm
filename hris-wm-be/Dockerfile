FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server . \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bootstrap ./cmd/bootstrap

# distroless/static debug: CA certs (OSS https) + tzdata + busybox sh (for Dokploy terminal: ./migrate up, ./bootstrap), non-root
FROM gcr.io/distroless/static-debian12:debug-nonroot
WORKDIR /app
COPY --from=build /out/ /app/
COPY --from=build /src/migrations /app/migrations
ENV TZ=Asia/Jakarta APP_ADDR=0.0.0.0:5202
EXPOSE 5202
ENTRYPOINT ["/app/server"]
