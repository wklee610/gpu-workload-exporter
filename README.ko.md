# GPU Workload Exporter

[English](README.md) | **[한국어](README.ko.md)**

[![License](https://img.shields.io/badge/license-Apache%202.0-blue?style=flat-square)](LICENSE)
[![Release](https://img.shields.io/github/v/release/wklee610/gpu-workload-exporter?style=flat-square)](https://github.com/wklee610/gpu-workload-exporter/releases/latest)
[![Release downloads](https://img.shields.io/github/downloads/wklee610/gpu-workload-exporter/total?style=flat-square&logo=github)](https://github.com/wklee610/gpu-workload-exporter/releases)
[![Docker pulls](https://img.shields.io/docker/pulls/wklee610/gpu-workload-exporter?style=flat-square&logo=docker&logoColor=white)](https://hub.docker.com/r/wklee610/gpu-workload-exporter)
[![GPU metrics dashboard imports](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fgrafana.com%2Fapi%2Fdashboards%2F26296&query=%24.downloads&label=gpu%20metrics%20dashboard&suffix=%20imports&color=F46800&logo=grafana&logoColor=white&style=flat-square&cacheSeconds=300)](grafana/)
[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/gpu-workload-exporter&style=flat-square)](https://artifacthub.io/packages/helm/gpu-workload-exporter/gpu-workload-exporter)

GPU Workload Exporter는 **각 NVIDIA GPU를 어떤 Linux 사용자와 프로세스가 쓰고 있는지** 보여 주는 Prometheus 익스포터입니다. GPU 메모리와 사용률을 호스트 PID에 연결해, Prometheus나 Grafana에서 GPU를 점유한 작업을 찾고 Docker 이미지까지 확인할 수 있습니다.

[대시보드](#grafana-대시보드) · [수집 지표](#수집-지표) · [Prometheus와 알림](#prometheus와-알림) · [배포](#배포) · [한계](#한계) · [개발](#개발) · [변경 이력](CHANGELOG.md)

## 동작 방식

Linux GPU 서버마다 익스포터를 하나씩 실행합니다. 기본 5초마다 NVIDIA NVML에서 수집한 GPU 정보와 Linux 프로세스 정보를 연결합니다. Prometheus는 `/metrics`에서 가장 최근에 수집을 마친 결과를 읽습니다. GPU 온도와 장치 전체 사용률은 기존 DCGM Exporter에서 수집합니다.

| 데이터 출처 | 확인할 수 있는 정보 |
| --- | --- |
| NVIDIA NVML | GPU UUID, 연산·그래픽 컨텍스트, GPU 메모리, 드라이버가 제공하는 프로세스별 SM 사용률 |
| Linux procfs와 passwd | 호스트 PID, 유효 UID, 사용자명, 프로세스명, 실행 시간, 선택적으로 전체 실행 명령어 |
| Docker | cgroup에서 확인한 컨테이너 ID와 Docker API 연동 시 제공되는 컨테이너 이름, 이미지 이름 및 이미지 ID |

### 실행 계정과 요청자

`username`은 프로세스의 Linux 유효 계정이고, `initiator`는 로그인 계정 또는 Docker 라벨로 표시한 요청자입니다. 예를 들어 alice가 `sudo`로 학습을 시작하면 `username="root"`와 `initiator="alice"`가 함께 표시될 수 있습니다.

| 출처 | 요청자 확인 방법 |
| --- | --- |
| **loginuid** | 호스트 작업은 `/proc/<pid>/loginuid`를 호스트 passwd 파일에서 조회합니다. 이름을 찾지 못하면 숫자 UID를 표시합니다. UID 0도 유효합니다. |
| **docker_label** | Docker 컨테이너로 식별되면 [Docker 정보 조회](#docker-컨테이너-이름과-이미지-조회)를 켠 환경에서 지정한 라벨(기본 `gpu.owner`)을 읽습니다. 사용자가 직접 입력할 수 있는 값입니다. |
| **unknown** | 로그인 UID가 없거나 미설정(4294967295)인 경우, 또는 컨테이너에 유효한 요청자 라벨이 없는 경우 `initiator`를 비워 둡니다. Docker 데몬의 로그인 UID를 요청자로 사용하지 않습니다. |

## Grafana 대시보드

[![가상 서버 네 대의 GPU 사용 현황을 사용자와 프로세스별로 보여 주는 Grafana 대시보드](grafana/preview.png)](grafana/)

Grafana의 **Dashboards → New → Import**에서 [대시보드 JSON](https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/charts/gpu-workload-exporter/dashboards/gpu-workloads.json)을 업로드한 뒤 Prometheus를 선택하세요. 요청자 패널을 사용하려면 이 파일이나 Helm 차트를 이용하세요. Grafana.com ID **26296**의 리비전 1에는 이전 화면이 들어 있습니다. 미리보기는 서버 네 대의 모의 데이터로 만들었습니다. 온도 패널에는 DCGM Exporter가 필요합니다.

**Running workloads** 표에는 실행 계정(**Username**), 요청자(**Initiator**), 식별 출처(**Source**)와 **Login UID**가 별도로 표시됩니다. **VRAM by username**과 **VRAM by initiator**에서 각각의 메모리 사용량을 비교할 수 있습니다. 요청자별 그래프에는 요청자를 확인한 작업만 포함됩니다. 기존 대시보드는 다시 가져오고, 중앙에 집계값만 전송한다면 [집계 규칙](examples/rules.yml)도 갱신하세요.

여러 서버의 `instance` 값이 같다면 **Dashboard settings → Variables**에서 `host_label`에 서버를 구분하는 라벨 이름을 입력하세요. 예를 들어 서버별로 `hostname`을 사용한다면 `host_label` 값도 `hostname`으로 지정합니다. 패널별 요구 사항은 [대시보드 문서](grafana/)에서 확인할 수 있습니다.

## 수집 지표

GPU별 지표에는 `gpu`(호스트 내 장치 번호)와 `uuid`(NVML UUID)가 붙습니다. 프로세스별 지표에는 호스트 `pid`도 포함됩니다. 한 프로세스가 같은 GPU에서 연산과 그래픽 컨텍스트를 모두 사용하면 한 번만 집계합니다. 여러 GPU를 사용하면 각 GPU에 한 번씩 집계합니다.

| 지표 이름 | 의미 |
| --- | --- |
| `gpu_workload_build_info` | `version`과 `source`(nvml 또는 demo)를 표시하며 값은 항상 1 |
| `gpu_workload_collector_success` | 수집기(`collector`)별 성공은 1, 실패는 0. nvml, procfs와 활성화한 경우 docker를 표시 |
| `gpu_workload_last_poll_timestamp_seconds` | 가장 최근에 완료된 수집의 시작 시각(유닉스 타임스탬프, 초) |
| `gpu_workload_processes` | GPU별 고유 PID 수. 실행 중인 프로세스가 없으면 0 |
| `gpu_workload_process_info` | 프로세스와 컨테이너 정보를 라벨로 제공하며 값은 항상 1 |
| `gpu_workload_memory_bytes` | 해당 PID가 이 GPU에서 점유한 메모리(바이트) |
| `gpu_workload_sm_utilization_ratio` | 수집 구간에서 관측한 가장 최근의 프로세스별 SM 사용률(0에서 1 사이) |
| `gpu_workload_running_seconds` | Linux 프로세스 시작 후 경과 시간(초). 실제 GPU 사용 시간보다 길 수 있음 |

모든 지표는 게이지입니다. `gpu_workload_process_info`에만 `context`, `uid`, `username`, `loginuid`, `initiator`, `initiator_source`, `process`, `container_id`, `container_name`, `image`, `image_id`와 선택 항목인 `command`가 붙습니다. 알 수 없는 정보는 빈 값으로 표시하고, passwd 파일에서 사용자명을 찾지 못하면 숫자 UID를 표시합니다. 조회할 Docker ID가 없으면 Docker 수집은 성공으로 처리합니다.

## Prometheus와 알림

1. 서버별 Prometheus에 [수집 설정](examples/prometheus.yml)의 작업을 추가하세요. 같은 Docker 네트워크에서는 `gpu-workload-exporter:9837`, 호스트 네트워크에서는 `127.0.0.1:9837`을 사용합니다.
2. 로컬 Prometheus에 [집계 규칙](examples/rules.yml)을 적용해 GPU·사용자·이미지별 메모리 사용량을 집계하세요. 예시는 서버당 Prometheus 한 대를 가정합니다. Prometheus Agent 모드에서는 로컬 규칙을 평가할 수 없습니다.
3. `remote_write`로 전송할 때 서버별 고유 라벨을 `external_labels`에 유지하세요. 집계 결과를 검증한 뒤 예시의 `write_relabel_configs`를 적용하면 PID별 시계열은 로컬에만 남습니다. 이 경우 프로세스 표와 SM 사용률 패널은 로컬 Prometheus에 연결해야 합니다.
4. 중앙 Prometheus에 [알림 규칙](examples/alerts.yml)을 적용하고 Alertmanager로 알림을 보내거나, 같은 조건을 Grafana Alerting에 설정하세요. `remote_write` 전송 상태는 별도로 모니터링하세요.

### 프로세스별 GPU 메모리

다음 쿼리는 프로세스별 메모리 사용량을 GiB 단위로 표시하고 사용자와 이미지 정보를 붙입니다. 중앙에서 여러 서버를 조회할 때 `instance`가 중복된다면 `on` 목록에 서버별 고유 라벨을 추가하세요.

```promql
gpu_workload_memory_bytes / 1024^3
  * on (job, instance, gpu, uuid, pid) group_left (username, initiator, initiator_source, process, container_name, image)
    gpu_workload_process_info
```

### 알림 조건 예시

예시 규칙은 Prometheus 수집 실패, 익스포터 내부 오류, 수집 지연과 장시간의 그래픽 작업을 감지합니다. 아래 두 규칙에는 [DCGM 지표](https://docs.nvidia.com/datacenter/dcgm/latest/reference/dcgm-exporter-metrics.html)가 필요합니다. 낮은 사용률을 확인하는 규칙은 물리 GPU의 DCGM `UUID`와 NVML `uuid`를 연결하며 백분율과 비율 형식을 모두 지원합니다.

| 항목 | 조건 | 지속 시간 |
| --- | --- | --- |
| 낮은 GPU 사용률 | 메모리를 8 GiB 이상 점유한 상태에서 GPU 전체 사용률이 5% 미만 | 1시간 |
| 높은 온도 | GPU 온도가 80 °C 이상 | 5분 |

GPU 모델에 맞게 기준을 조정하고 대기 상태가 정상인 상시 추론 서비스는 낮은 사용률 알림에서 제외하세요. 알림은 운영자가 확인할 대상을 알려 주며 프로세스를 자동으로 종료하지 않습니다.

## 배포

[Docker 이미지](https://hub.docker.com/r/wklee610/gpu-workload-exporter/tags)와 [릴리스 바이너리](https://github.com/wklee610/gpu-workload-exporter/releases/tag/v0.0.3)는 Linux AMD64와 ARM64를 지원합니다. 환경에 따라 [Docker Compose](#nvidia-서버에서-docker-compose로-실행), [Linux 바이너리](#linux에서-바이너리로-실행), [Helm](#helm으로-배포) 중 하나를 선택하세요.

### GPU 없이 체험하기

첫 번째 `docker run`은 가상 프로세스 두 개의 정보를 JSON으로 출력합니다. 마지막 줄을 실행하면 [예시 지표](http://127.0.0.1:9837/metrics)를 확인할 수 있습니다. 데모 모드는 호스트 정보와 GPU 드라이버에 접근하지 않습니다.

```sh
docker pull wklee610/gpu-workload-exporter:0.0.3
docker run --rm wklee610/gpu-workload-exporter:0.0.3 --demo --once
docker run --rm -p 127.0.0.1:9837:9837 wklee610/gpu-workload-exporter:0.0.3 --demo --listen 0.0.0.0
```

### NVIDIA 서버에서 Docker Compose로 실행

Linux 호스트에서 `nvidia-smi`가 정상 동작하는지 확인하세요. [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html)과 Docker Compose 2.30 이상을 준비하고 저장소 루트에서 실행합니다.

```sh
docker compose up -d --build
curl -fsS http://127.0.0.1:9837/metrics
```

[기본 Compose 설정](compose.yaml)은 호스트의 PID와 cgroup 네임스페이스를 공유하고 호스트의 passwd 파일을 읽기 전용으로 연결합니다. 호스트 포트는 루프백에만 공개합니다. 컨테이너는 읽기 전용 루트 파일시스템에서 UID 65534로 실행되며 추가 시스템 권한을 갖지 않습니다. 익스포터에는 인증과 TLS 기능이 없으므로 신뢰할 수 있는 클라이언트만 접근하도록 제한하세요.

#### Docker 컨테이너 이름과 이미지 조회

기본 설정은 cgroup v1과 v2 경로에서 컨테이너 ID를 읽습니다. `--docker-socket`에 Unix 소켓 경로를 지정하면 Docker ID가 있는 수집 주기마다 실행 중인 컨테이너 목록을 한 번 조회합니다.

**Docker 소켓은 호스트 관리 권한에 준하는 접근을 허용합니다.** 읽기 전용 마운트도 Docker API 쓰기 요청을 막지 못합니다. 가능하면 `GET /containers/json`만 허용하는 프록시를 사용하세요. 아래 [추가 Compose 설정](compose.docker.yaml)은 신뢰할 수 있는 서버에서 root 권한으로 실행 중인 Docker 데몬에 직접 연결합니다.

```sh
export DOCKER_GID="$(stat -c '%g' /var/run/docker.sock)"
docker compose -f compose.yaml -f compose.docker.yaml up -d --build
```

요청자 라벨은 **GPU 작업용 컨테이너**를 생성할 때 지정합니다. 아래 예시에서는 `IMAGE` 환경 변수에 사용할 GPU 이미지 이름을 지정했다고 가정합니다.

```sh
docker run --gpus all --label "gpu.owner=$(id -un)" "$IMAGE"
```

다른 키를 쓰려면 익스포터에 `--docker-owner-label=team.owner`를 지정하거나 Compose 추가 설정에서 `GPU_OWNER_LABEL=team.owner`를 사용하세요. 빈 값으로 설정하면 요청자 라벨을 조회하지 않습니다. 지정한 라벨 값만 노출됩니다. 공백 없는 128자 이내의 계정명을 사용하세요. 기존 컨테이너의 라벨을 변경하려면 다시 생성해야 합니다. 이후 `docker exec`를 실행한 사람이 누구인지는 이 라벨로 확인할 수 없습니다.

#### 전체 실행 명령어를 로컬에서 확인

위 설정을 적용한 뒤 다음 명령으로 JSON 스냅샷을 한 번만 출력할 수 있습니다. 기본 구성에서는 `--docker-socket` 옵션을 생략하세요. 실행 중인 익스포터의 설정은 유지됩니다.

```sh
docker compose exec -T gpu-workload-exporter gpu-workload-exporter \
  --once --include-command --passwd /host/etc/passwd \
  --docker-socket /var/run/docker.sock
```

**실행 인자에는 토큰이나 비밀번호가 포함될 수 있습니다.** 명령어 수집은 기본적으로 꺼져 있습니다. 서버에 `--include-command`를 켜면 `gpu_workload_process_info`의 `command` 라벨에 인자가 그대로 노출됩니다. 중앙 전송을 차단해도 수집 엔드포인트와 로컬 Prometheus에는 남습니다.

### Linux에서 바이너리로 실행

[릴리스](https://github.com/wklee610/gpu-workload-exporter/releases/tag/v0.0.3)에서 시스템에 맞는 압축 파일과 `SHA256SUMS`를 내려받아 같은 디렉터리에서 실행하세요. ARM64 서버에서는 `amd64`를 `arm64`로 바꾸세요.

```sh
sha256sum --ignore-missing -c SHA256SUMS
tar -xzf gpu-workload-exporter_0.0.3_linux_amd64.tar.gz
./gpu-workload-exporter --once
./gpu-workload-exporter --listen 127.0.0.1 --port 9837 --interval 5
```

실제 GPU 수집에는 NVIDIA 드라이버와 [NVML](https://github.com/NVIDIA/go-nvml)이 필요합니다. 바이너리는 Debian 12의 glibc로 빌드했습니다. 호환되지 않는 환경에서는 컨테이너를 사용하거나 직접 빌드하세요. `--proc`과 `--passwd`로 기본 경로를 바꿀 수 있습니다. `--once`로 실행하면 수집이 불완전한 경우 종료 코드 1을 반환합니다. 전체 옵션은 `--help`에서 확인하세요.

### Helm으로 배포

[Helm 차트](charts/gpu-workload-exporter/)는 노드마다 익스포터를 실행하는 DaemonSet과 포트 9837의 헤드리스 Service를 배포합니다. NVIDIA 런타임을 확인하고 `kubectl get nodes -L nvidia.com/gpu.present`로 대상 Linux 노드에 기본 선택 라벨인 `nvidia.com/gpu.present=true`가 있는지 확인하세요.

```sh
helm repo add gwe https://raw.githubusercontent.com/wklee610/gpu-workload-exporter/main/helm-repo
helm repo update gwe
helm upgrade --install gwe gwe/gpu-workload-exporter --version 0.0.3 \
  --namespace monitoring --create-namespace
kubectl -n monitoring get daemonset,pods -l app.kubernetes.io/instance=gwe
```

네임스페이스에서 `hostPID`와 호스트 `/etc/passwd`의 읽기 전용 마운트를 허용해야 합니다. 차트는 Docker 소켓을 연결하지 않으며 containerd 이미지와 Kubernetes 작업 제출자를 수집하지 않습니다. Prometheus Operator 또는 Grafana 사이드카를 쓴다면 [ServiceMonitor와 대시보드 설정 예시](charts/gpu-workload-exporter/README.md#prometheus-operator-and-grafana)를 참고하세요.

## 한계

- **사용자**는 호스트에서 관측한 Linux 유효 UID를 기준으로 표시합니다. 로그인 UID는 호스트 로그인 설정에 따라 달라집니다. Docker 라벨은 사용자가 직접 지정하거나 이미지에서 상속될 수 있으므로 조치 전에는 인증된 실행 기록과 대조하세요.
- **명령어**는 현재 `/proc/<pid>/cmdline`의 인자를 셸 인용 형식으로 재구성합니다. 프로세스가 인자를 변경할 수 있으며 노트북 셀 내용과 셸 기록은 포함되지 않습니다.
- **수집 주기**보다 짧은 작업은 놓칠 수 있습니다. procfs 접근 제한, PID 재사용, 컨테이너 삭제로 일부 정보가 누락될 수 있습니다. 별도의 실행 이력은 저장하지 않습니다.
- **SM 사용률이나 메모리 값**을 읽지 못하면 해당 지표를 생략합니다. 값이 없다는 이유만으로 유휴 상태라고 판단할 수 없습니다. MIG와 MPS 지원은 드라이버에 따라 다르며 개별 MIG 인스턴스나 MPS 클라이언트 대신 물리 GPU UUID 단위로 표시합니다.
- **수집 상태**는 HTTP 응답만으로 판단하기 어렵습니다. Prometheus `up`과 함께 수집기별 성공 여부와 마지막 수집 시각을 확인하세요. 장치 조회에 실패하면 해당 GPU의 프로세스 수는 생략합니다.

## 개발

| 디렉터리 | 역할 |
| --- | --- |
| [cmd/gpu-workload-exporter](cmd/gpu-workload-exporter/) | 실행 옵션, 수집 주기 관리, HTTP 서버 시작과 종료 |
| [internal/gpu](internal/gpu/) | NVIDIA NVML을 통한 GPU와 프로세스 정보 수집 |
| [internal/metadata](internal/metadata/) | Linux procfs, passwd, Docker 정보 조회 |
| [internal/workload](internal/workload/) | GPU 측정값과 호스트 정보를 연결해 스냅샷 생성 |
| [internal/metrics](internal/metrics/) | Prometheus 수집기와 지표 응답 처리 |

저장소 루트에서 아래 명령을 실행하세요. 첫 줄은 Linux에서 Go 1.26과 C 컴파일러로 빌드하는 방법이며, 나머지 두 줄은 Docker로 빌드하고 데모를 실행하는 방법입니다. Linux 외의 운영체제에서는 데모 모드만 지원합니다.

```sh
CGO_ENABLED=1 go build -o gpu-workload-exporter ./cmd/gpu-workload-exporter
docker build -t gpu-workload-exporter:0.0.3 .
docker run --rm gpu-workload-exporter:0.0.3 --demo --once --include-command
```

테스트에는 NVML 모의 데이터, 임시 procfs 파일과 로컬 Unix 소켓을 사용합니다. Prometheus 예시는 `promtool`로 검증합니다.

```sh
go mod verify
go vet ./...
go test -race ./...
go run ./cmd/gpu-workload-exporter --demo --once
promtool check config examples/prometheus.yml
promtool check rules examples/alerts.yml
promtool test rules examples/rules.test.yml
```

여러 서버에 배포하기 전에 NVIDIA GPU 호스트에서 SSH 작업과 Docker 작업을 하나씩 실행해 `nvidia-smi`의 PID, 호스트 사용자와 컨테이너 이미지가 수집 결과와 일치하는지 확인하세요.

## 라이선스

[Apache License 2.0](LICENSE)
