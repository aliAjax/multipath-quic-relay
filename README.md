# Multipath QUIC Edge Relay

纯 Go 1.23 边缘中继控制服务。数据面协议解析保持在 `pkg/quicwire`，领域状态机不依赖 HTTP 或数据库，外部资源通过适配器接入。服务支持受控连接、路径探测/评分/迁移、连接级流控、租户并发额度和令牌桶带宽治理；不记录明文 payload。

## Quick start

```bash
go mod tidy
gofmt -w $(find . -name '*.go')
go test ./...
go vet ./...
go build ./...
go run ./cmd/relay
```

另一个终端运行 `make smoke`。默认 HTTP 端口为 `8080`，UDP QUIC 适配端口为 `4433`。环境变量覆盖 YAML：`RELAY_HTTP_ADDR`、`RELAY_UDP_ADDR`、`RELAY_CONFIG`。

## Architecture

```mermaid
flowchart LR
  UDP[UDP QUIC adapter] --> Wire[quic_wire codec]
  HTTP[REST /api/v1] --> App[Application service]
  App --> Conn[Connection state machine]
  App --> Paths[Path manager]
  App --> QoS[Tenant QoS buckets]
  App --> Store[Session lease store]
  Conn --> Repo[Repository port]
```

## Domain state

```mermaid
stateDiagram-v2
  [*] --> handshaking
  handshaking --> established: handshake authenticated
  established --> draining: migrate/operator drain
  draining --> established: new path accepted
  draining --> closed: timeout/close
  established --> closed: protocol error
```

## Safety properties

- QUIC varint、长短 header、ACK range、STREAM、CRYPTO、MAX_DATA、PATH、CONNECTION_CLOSE 有边界检查；未知帧返回明确错误。
- 路径评分结合 RTT、丢包和拥塞窗口；迁移要求 active path，并通过 session fencing 防止旧状态覆盖新租约。
- 令牌桶和并发配额在租户维度隔离；流控超额返回错误，不隐式丢弃。
- 0-RTT、TLS 密钥更新和真实加密握手由 `crypto_session` 适配端口预留，当前不支持的能力应返回 unsupported，而不是伪造成功。

## Operations

`deployments/k8s` 提供 Deployment/Service，`docker-compose.yml` 提供本地容器，`migrations/001_init.sql` 定义会话租约和审计表。SLO 建议：API 可用性 99.9%，健康探针 p95 < 100ms；连接迁移完成率 >= 99%。故障演练包括 UDP 丢包/乱序、路径断开、租户超额、进程优雅停机和租约过期恢复。
