# Threat model

攻击面包括畸形 UDP 包、超大 varint/帧、CID 伪造、租户耗尽、0-RTT 重放和旧节点恢复写入。缓解措施：长度上限、未知帧拒绝、租户公平配额、opaque session fencing、日志脱敏、超时/熔断端口。密钥材料只存在于 crypto 适配器内存，禁止持久化。
