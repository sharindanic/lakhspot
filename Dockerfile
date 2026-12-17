# Optional: run the LakhSpot server in Docker. Ollama still runs on the Mac
# itself (it needs the Apple GPU), reached via host.docker.internal.
FROM node:22-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json web/
RUN npm --prefix web ci
COPY scripts scripts
COPY web web
RUN npm --prefix web run build

FROM golang:1.27-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -o /out/lakhspot ./cmd/server && CGO_ENABLED=0 go build -o /out/lakhspot-import ./cmd/import

FROM alpine:3
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=go /out/ /app/
COPY --from=web /src/web/dist /app/web/dist
ENV LAKHSPOT_DATA=/app/data OLLAMA_URL=http://host.docker.internal:11434
EXPOSE 8443 8080
CMD ["/app/lakhspot"]
