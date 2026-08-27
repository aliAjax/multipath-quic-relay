CREATE TABLE relay_sessions (id TEXT PRIMARY KEY, connection_id TEXT NOT NULL, tenant_id TEXT NOT NULL, fencing BIGINT NOT NULL, expires_at TIMESTAMP NOT NULL, summary JSONB NOT NULL);
CREATE UNIQUE INDEX relay_sessions_connection ON relay_sessions(connection_id);
CREATE TABLE relay_audit (id BIGSERIAL PRIMARY KEY, event_type TEXT NOT NULL, tenant_id TEXT, payload_hash BYTEA NOT NULL, created_at TIMESTAMP NOT NULL);
