# syntax=docker/dockerfile:1

# Sesame for self-hosting: one static binary, its public assets and a storage folder. Run it with deploy/compose.yml.
# `sesame start` migrates, prints the setup link on a fresh install, then serves the app with its queue worker and
# scheduler, so the image needs no entrypoint script.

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
COPY --from=binary /out/sesame /usr/local/bin/sesame
COPY --from=binary --chown=nonroot:nonroot /out/storage /app/storage
COPY --from=assets /src/public /app/public
ENV SERVER_HOST=0.0.0.0
EXPOSE 8000
VOLUME /app/storage
ENTRYPOINT ["sesame"]
CMD ["start"]
