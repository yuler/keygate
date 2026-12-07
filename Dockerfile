# syntax=docker/dockerfile:1

FROM node:22-bookworm AS webbuild
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml* web/package-lock.json* ./
RUN corepack enable && (pnpm install --frozen-lockfile || pnpm install)
COPY web/ ./
RUN pnpm build

FROM golang:1.24-bookworm AS gobuild
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=webbuild /src/web/dist/ ./cmd/keygate/webdist/
RUN rm -f ./cmd/keygate/webdist/.keep && CGO_ENABLED=0 go build -o /out/keygate ./cmd/keygate

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=gobuild /out/keygate /app/keygate
ENV KEYGATE_ADDR=:8080 \
    KEYGATE_DB_PATH=/data/keygate.db
VOLUME ["/data"]
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/keygate"]
