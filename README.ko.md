# GPU Workload Exporter 0.0.2

[![License](https://img.shields.io/badge/license-Apache%202.0-blue?style=flat-square)](LICENSE)
[![Release](https://img.shields.io/github/v/release/wklee610/gpu-workload-exporter?style=flat-square)](https://github.com/wklee610/gpu-workload-exporter/releases/latest)
[![Release downloads](https://img.shields.io/github/downloads/wklee610/gpu-workload-exporter/total?style=flat-square&logo=github)](https://github.com/wklee610/gpu-workload-exporter/releases)
[![Docker pulls](https://img.shields.io/docker/pulls/wklee610/gpu-workload-exporter?style=flat-square&logo=docker&logoColor=white)](https://hub.docker.com/r/wklee610/gpu-workload-exporter)
[![GPU metrics dashboard imports](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fgrafana.com%2Fapi%2Fdashboards%2F26296&query=%24.downloads&label=gpu%20metrics%20dashboard&suffix=%20imports&color=F46800&logo=grafana&logoColor=white&style=flat-square&cacheSeconds=300)](grafana/)
[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/gpu-workload-exporter&style=flat-square)](https://artifacthub.io/packages/helm/gpu-workload-exporter/gpu-workload-exporter)

[English and metric reference](README.md)

Linux 서버에서 NVIDIA GPU를 사용하는 프로세스와 계정, Docker 이미지를 연결하는 Prometheus exporter입니다. 기존 DCGM Exporter로 온도와 오류를 계속 수집하고 이 서비스로 작업 정보를 보완합니다.

## Grafana 대시보드

[![가상 호스트 네 대의 GPU 워크로드를 표시한 Grafana 화면](grafana/preview.png)](grafana/)

Grafana의 **Dashboards → New → Import**에서 ID **26296**을 입력하고 Prometheus를 선택하세요. [JSON 파일](https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/charts/gpu-workload-exporter/dashboards/gpu-workloads.json)을 직접 불러와도 됩니다. 온도 패널에는 DCGM Exporter가 필요합니다. 미리보기에는 모의 데이터를 사용했습니다.

중앙 Prometheus에서 여러 서버의 `instance` 값이 같다면 `remote_write`에 서버별 고유 라벨을 포함하세요. Grafana의 **Dashboard settings → Variables**에서 `host_label` 값을 서버를 구분하는 라벨 이름으로 바꾸면 호스트별로 필터링할 수 있습니다. 예를 들어 서버 라벨이 `hostname`이면 `host_label`에 `hostname`을 입력하세요.

## 0.0.1에서 업그레이드하기

0.0.2부터 Go로 빌드합니다. 기존 Docker 이미지는 태그를 `0.0.2`로 바꾸면 됩니다. Prometheus 설정, 실행 옵션, JSON 필드, 메트릭, Grafana 대시보드는 그대로 사용합니다. 되돌릴 때는 이미지 태그를 `0.0.1`로 지정하세요.

기존에 pip로 설치했다면 [GitHub 릴리스](https://github.com/wklee610/gpu-workload-exporter/releases/tag/v0.0.2)에서 Linux AMD64 또는 ARM64 압축 파일과 `SHA256SUMS`를 받으세요. 0.0.2는 Python 패키지를 제공하지 않습니다. 바이너리는 Debian 12의 glibc를 사용해 빌드했습니다. 호스트의 glibc가 호환되지 않으면 컨테이너를 사용하거나 Linux에서 Go 1.26과 C 컴파일러로 `CGO_ENABLED=1 go build -o gpu-workload-exporter ./cmd/gpu-workload-exporter`를 실행하세요. GPU를 수집하려면 NVIDIA 드라이버와 NVML이 필요합니다.

## Docker Hub에서 바로 실행하기

```bash
docker pull wklee610/gpu-workload-exporter:0.0.2
docker run --rm wklee610/gpu-workload-exporter:0.0.2 --demo --once
```

Linux AMD64와 ARM64를 지원합니다. Kubernetes 환경에서는 [Helm 차트](charts/gpu-workload-exporter/)를 사용할 수 있습니다.

## Kubernetes에서 Helm으로 배포하기

Linux GPU 노드에 NVIDIA 드라이버와 컨테이너 런타임이 필요합니다. 기본 선택자는 `nvidia.com/gpu.present=true`입니다. 먼저 `kubectl get nodes -L nvidia.com/gpu.present`로 확인하세요.

```bash
helm repo add gwe https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/helm-repo
helm repo update gwe
helm upgrade --install gwe gwe/gpu-workload-exporter --version 0.0.2 \
  --namespace monitoring --create-namespace
kubectl -n monitoring get daemonset,pods -l app.kubernetes.io/instance=gwe
```

노드별 DaemonSet과 포트 9837의 헤드리스 Service가 설치됩니다. 네임스페이스에서 `hostPID`와 읽기 전용 호스트 `/etc/passwd` 마운트를 허용해야 합니다. 기본 설정으로 Docker 소켓을 마운트하지 않으며 containerd 이미지와 Kubernetes 작업 제출자는 수집하지 않습니다.

Prometheus Operator를 사용한다면 `--set serviceMonitor.enabled=true`와 환경에 맞는 선택 라벨을 추가하세요. Grafana 사이드카를 사용한다면 `--set dashboard.enabled=true --set-string dashboard.datasourceUid=실제UID`를 추가하세요. [Helm 설정 예시](charts/gpu-workload-exporter/README.md)를 참고하세요.

## 소스에서 직접 빌드하기

```bash
docker build -t gpu-workload-exporter:0.0.2 .
docker run --rm gpu-workload-exporter:0.0.2 --demo --once --include-command
```

데모는 가상의 작업 두 개를 JSON으로 출력합니다. 실제 서버 설정에 `--demo`를 넣으면 안 됩니다.

## NVIDIA 서버 한 대에 설치하기

Linux, NVIDIA 드라이버, NVIDIA Container Toolkit, Docker Compose 2.30 이상이 필요합니다. 저장소 루트에서 실행합니다.

```bash
docker compose up -d --build
curl -fsS http://127.0.0.1:9837/metrics
```

기본 설정은 GPU별 PID, Linux 유효 UID와 사용자명, 프로세스 이름, Docker 컨테이너 ID, VRAM, 프로세스 실행 시간과 수집 가능한 SM 사용률을 제공합니다. 호스트의 `/etc/passwd`에서 찾을 수 없는 계정은 UID로 표시합니다.

### 컨테이너 이름과 이미지까지 조회하기

Docker 소켓은 호스트 관리 권한에 준하는 접근을 허용합니다. `:ro` 마운트도 Docker API의 쓰기 요청을 차단하지 않습니다. 운영 환경에서는 가능하면 `GET /containers/json`만 허용하는 별도 Unix 소켓을 사용하세요. 아래는 신뢰할 수 있는 서버에서 기본 Docker 소켓에 직접 연결하는 예시입니다.

```bash
export DOCKER_GID="$(stat -c '%g' /var/run/docker.sock)"
docker compose -f compose.yaml -f compose.docker.yaml up -d --build
```

### 전체 실행 명령어를 로컬에서 한 번만 확인하기

위에서 Docker 이미지 조회를 설정했다면 다음 명령으로 사용자, 실행 인자, 이미지 정보를 함께 확인할 수 있습니다.

```bash
docker compose exec -T gpu-workload-exporter gpu-workload-exporter \
  --once --include-command --passwd /host/etc/passwd \
  --docker-socket /var/run/docker.sock
```

기본 구성에서는 마지막 `--docker-socket` 옵션을 생략합니다. `--once`는 새 스냅샷을 출력하고 종료하므로 실행 중인 서버 설정은 바뀌지 않습니다.

- 전체 명령어는 현재 `/proc/<pid>/cmdline`의 인자를 셸 인용 형식으로 재구성합니다. 셸 기록이나 노트북 내부 코드는 포함되지 않습니다.
- 명령어에 토큰이나 암호가 포함될 수 있습니다. 서버 실행 옵션에 `--include-command`를 넣으면 메트릭의 `command` 라벨에도 원문이 노출됩니다. 기본값은 비활성화입니다.
- 컨테이너가 root로 실행되면 호스트에서 관측된 계정도 root일 수 있습니다. 실제 실행 요청자를 확인하려면 인증된 실행 기록을 별도로 연결해야 합니다.

## 기존 Prometheus와 연결하기

1. 로컬 Prometheus와 exporter를 같은 Docker 네트워크에 연결하고 [수집 설정](examples/prometheus.yml)의 job을 기존 설정에 추가합니다. 호스트 네트워크를 쓰면 대상은 `127.0.0.1:9837`입니다.
2. [집계 규칙](examples/rules.yml)은 각 호스트의 Prometheus에 추가합니다. Agent 모드에서는 로컬 규칙 평가가 지원되지 않습니다.
3. 기존 `remote_write`와 서버별 고유 라벨을 유지합니다. 중앙에서 PID별 이력이 필요 없다면 예시의 `write_relabel_configs`로 상세 메트릭만 제외합니다. 이 경우 중앙에서는 개별 PID나 명령어를 볼 수 없습니다.
4. [알림 예시](examples/alerts.yml)를 중앙 Prometheus에서 검토합니다. 실제 알림 전송에는 기존 Alertmanager 연동이 필요합니다. Grafana 관리형 알림을 쓰면 예시의 PromQL과 지속 시간을 Grafana에 설정합니다.

GPU 전체 사용률 5% 미만과 VRAM 8 GiB 이상 점유가 한 시간 지속되면 검토 대상으로 표시합니다. 상시 추론 서버 등 정상적으로 대기하는 작업을 제외하고, 온도 기준은 GPU 모델별로 조정하세요. 자동으로 프로세스를 종료하지 않습니다.

## 소스 구조

실행 진입점과 HTTP 서버는 [cmd/gpu-workload-exporter](cmd/gpu-workload-exporter/)에 있습니다. [internal](internal/)은 GPU 수집(`gpu`), Linux·Docker 정보 조회(`metadata`), 스냅샷 구성(`workload`), Prometheus 출력(`metrics`)으로 나뉩니다. 테스트는 각 패키지에서 관리합니다.

```bash
go run ./cmd/gpu-workload-exporter --demo --once
go test -race ./...
```

## 배포 전 점검

- 호스트에서 `nvidia-smi`와 `gpu_workload_process_info`의 GPU UUID와 PID를 비교합니다.
- SSH 작업과 Docker 작업을 한 개씩 띄워 계정과 이미지가 예상과 일치하는지 확인합니다.
- `gpu_workload_collector_success`와 `gpu_workload_last_poll_timestamp_seconds`를 점검합니다. 사용률이 제공되지 않을 때는 시계열이 생기지 않습니다.
- 테스트 호스트에서 먼저 수집량과 라벨을 확인한 뒤 배포 범위를 넓히세요.
