# syntax=docker/dockerfile:1
# GAUS API: static Go binary (no CGO), distroless runtime, non-root.
FROM golang:1.24-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# nodynamic: the webp/avif modules must not pull in purego (which makes the binary dynamic)
RUN go build -tags nodynamic -ldflags="-s -w" -o /out/gaus-api ./cmd/gaus-api \
 && mkdir -p /out/data/media && chown -R 65532:65532 /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/gaus-api /gaus-api
# The media volume is mounted at /data/media; ownership comes from the image on first use of a named volume.
COPY --from=build --chown=65532:65532 /out/data /data
ENV LISTEN_ADDR=:8081 MEDIA_DIR=/data/media
USER 65532:65532
EXPOSE 8081
VOLUME ["/data/media"]
HEALTHCHECK --interval=15s --timeout=4s --start-period=20s --retries=4 CMD ["/gaus-api", "healthcheck"]
ENTRYPOINT ["/gaus-api"]
CMD ["serve"]
