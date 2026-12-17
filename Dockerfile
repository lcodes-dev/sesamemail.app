# syntax=docker/dockerfile:1

# Sesame for self-hosting: one static binary with its public assets. Run it with deploy/compose.yml.

FROM --platform=$BUILDPLATFORM node:24-alpine AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS binary
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/sesame . \
    && mkdir -p /out/storage/app/public /out/storage/app/private /out/storage/logs

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=binary --chown=nonroot:nonroot /out/ /app/
COPY --from=assets /src/public /app/public
ENV SERVER_HOST=0.0.0.0
EXPOSE 8000
VOLUME /app/storage
ENTRYPOINT ["/app/sesame"]
CMD ["start"]
