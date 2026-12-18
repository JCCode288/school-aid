# Build context: the repository root.
FROM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
COPY server/api/openapi.json /server/api/openapi.json
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
ARG AID_APP_VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=server /out/server /app/server
COPY --from=web /web/dist /app/web
COPY server/seed/data /app/seed/data
COPY deploy/tiles /app/tiles
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/app/server"]
CMD ["serve"]
