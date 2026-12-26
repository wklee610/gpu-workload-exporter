FROM python:3.12-slim AS builder
WORKDIR /build
COPY pyproject.toml README.md LICENSE ./
COPY src/ src/
RUN python -m pip install --no-cache-dir --prefix=/install . \
    nvidia-ml-py==13.620.70 prometheus-client==0.27.0

FROM python:3.12-slim
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 NVIDIA_DRIVER_CAPABILITIES=utility
COPY --from=builder /install/ /usr/local/
USER 65534:65534
EXPOSE 9837
ENTRYPOINT ["gpu-workload-exporter"]
CMD ["--listen", "0.0.0.0"]
