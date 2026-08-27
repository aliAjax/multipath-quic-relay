# Runbook

1. 检查 `/healthz` 和 `/readyz`。
2. 设置租户 quota 后再创建 connection，避免未配置租户占用资源。
3. 注入路径时使用唯一 ID；先观察 RTT/丢包，再执行迁移。
4. 排查异常时只导出 frame 元数据和摘要，不导出 payload。
5. 停机发送 SIGTERM，服务等待 HTTP 请求完成后退出；UDP 适配器由上层 context 取消。
