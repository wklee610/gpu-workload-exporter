FROM golang:1.26-bookworm AS deps
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

FROM deps AS build
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/gpu-workload-exporter ./cmd/gpu-workload-exporter
# Ship the licenses of modules actually linked into the exporter.
RUN set -eu; \
    cp "$(go env GOROOT)/LICENSE" /out/THIRD_PARTY_NOTICES; \
    go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/gpu-workload-exporter > /tmp/modules; \
    sort -u /tmp/modules | while read -r module version dir; do \
      printf '\n\n%s %s\n' "$module" "$version"; \
      cat "$dir"/LICENSE*; \
      if [ -f "$dir/NOTICE" ]; then cat "$dir/NOTICE"; fi; \
    done >> /out/THIRD_PARTY_NOTICES

FROM scratch AS binary
COPY --from=build /out/ /
COPY LICENSE /

FROM gcr.io/distroless/base-debian12:nonroot
ENV NVIDIA_DRIVER_CAPABILITIES=utility
COPY --from=build /out/gpu-workload-exporter /usr/local/bin/gpu-workload-exporter
COPY --from=build /out/THIRD_PARTY_NOTICES /usr/share/doc/gpu-workload-exporter/
COPY LICENSE /usr/share/doc/gpu-workload-exporter/
USER 65534:65534
EXPOSE 9837
ENTRYPOINT ["/usr/local/bin/gpu-workload-exporter"]
CMD ["--listen", "0.0.0.0"]
