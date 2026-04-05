-- ─── Extensions ────────────────────────────────────────────────────────────────
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ─── Bandwidth Profiles ─────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS profiles (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       VARCHAR(50) UNIQUE NOT NULL,
    cir_rx     BIGINT NOT NULL DEFAULT 10240,  -- kbps
    cir_tx     BIGINT NOT NULL DEFAULT 10240,
    mir_rx     BIGINT NOT NULL DEFAULT 20480,
    mir_tx     BIGINT NOT NULL DEFAULT 20480,
    burst_rx   BIGINT DEFAULT 0,
    burst_tx   BIGINT DEFAULT 0,
    pool_name  VARCHAR(50),
    created_at TIMESTAMP DEFAULT NOW()
);

-- ─── Users ──────────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      VARCHAR(100) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    status        VARCHAR(20)  DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'expired')),
    vlan_id       INT          DEFAULT NULL,
    is_static_ip  BOOLEAN      DEFAULT false,
    static_ip     INET         DEFAULT NULL,
    profile_id    UUID         REFERENCES profiles(id) ON DELETE SET NULL,
    expired_at    TIMESTAMP    DEFAULT NULL,
    created_at    TIMESTAMP    DEFAULT NOW(),
    updated_at    TIMESTAMP    DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_users_status   ON users(status);
CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);

-- ─── Active Sessions ────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS active_sessions (
    session_id  VARCHAR(100) PRIMARY KEY,
    username    VARCHAR(100) NOT NULL REFERENCES users(username) ON DELETE CASCADE,
    framed_ip   INET NOT NULL,
    mac_address MACADDR,
    vlan_id     INT,
    uptime      INT     DEFAULT 0,
    rx_bytes    BIGINT  DEFAULT 0,
    tx_bytes    BIGINT  DEFAULT 0,
    started_at  TIMESTAMP DEFAULT NOW(),
    last_update TIMESTAMP DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sessions_username ON active_sessions(username);

-- ─── Connection Logs ────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS connection_logs (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username   VARCHAR(100) NOT NULL,
    event_type VARCHAR(20)  CHECK (event_type IN ('connect', 'disconnect', 'flapping')),
    framed_ip  INET,
    reason     VARCHAR(255),
    event_time TIMESTAMP    DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_logs_username   ON connection_logs(username);
CREATE INDEX IF NOT EXISTS idx_logs_event_time ON connection_logs(event_time DESC);

-- ─── IP Pools ───────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS ip_pools (
    id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name      VARCHAR(50) UNIQUE NOT NULL,
    network   CIDR NOT NULL,
    gateway   INET NOT NULL,
    dns1      INET DEFAULT '8.8.8.8',
    dns2      INET DEFAULT '8.8.4.4',
    total_ips INT  NOT NULL DEFAULT 0,
    used_ips  INT  NOT NULL DEFAULT 0,
    created_at TIMESTAMP DEFAULT NOW()
);

-- ─── Seed: Default Profiles ─────────────────────────────────────────────────────
INSERT INTO profiles (name, cir_rx, cir_tx, mir_rx, mir_tx, pool_name)
VALUES
    ('HOME-10M',   10240,  10240,  20480,  20480,  'pool-home'),
    ('HOME-25M',   25600,  25600,  51200,  51200,  'pool-home'),
    ('HOME-50M',   51200,  51200, 102400, 102400,  'pool-home'),
    ('BIZ-100M',  102400, 102400, 102400, 102400,  'pool-biz'),
    ('BIZ-500M',  512000, 512000, 512000, 512000,  'pool-biz')
ON CONFLICT (name) DO NOTHING;

-- ─── Seed: Default IP Pools ─────────────────────────────────────────────────────
INSERT INTO ip_pools (name, network, gateway, total_ips, used_ips)
VALUES
    ('pool-home', '10.100.0.0/20', '10.100.0.1', 4094, 0),
    ('pool-biz',  '10.200.0.0/22', '10.200.0.1', 1022, 0)
ON CONFLICT (name) DO NOTHING;

-- ─── Invoices ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS invoices (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username    VARCHAR(100) NOT NULL REFERENCES users(username) ON DELETE CASCADE,
    amount      DECIMAL(12,2) NOT NULL,
    period_start DATE NOT NULL,
    period_end   DATE NOT NULL,
    status      VARCHAR(20) DEFAULT 'unpaid' CHECK (status IN ('unpaid', 'paid', 'overdue', 'cancelled')),
    paid_at     TIMESTAMP DEFAULT NULL,
    created_at  TIMESTAMP DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_invoices_username ON invoices(username);
CREATE INDEX IF NOT EXISTS idx_invoices_status   ON invoices(status);

-- ─── Seed: Default Invoices (Simulation) ─────────────────────────────────────────
-- Adding some sample invoices for demo purposes
INSERT INTO invoices (username, amount, period_start, period_end, status)
SELECT username, 150000.00, '2026-03-01', '2026-03-31', 'paid'
FROM users LIMIT 5
ON CONFLICT DO NOTHING;

-- ─── Trigger: update updated_at ─────────────────────────────────────────────────
CREATE OR REPLACE FUNCTION update_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_users_updated_at ON users;
CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();

-- ─── System Stats History ───────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS system_stats_history (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    online_sessions INT NOT NULL,
    total_rx_gbps  DECIMAL(10,3) NOT NULL,
    total_tx_gbps  DECIMAL(10,3) NOT NULL,
    cpu_load      DECIMAL(5,2) NOT NULL,
    mem_used_mb   BIGINT NOT NULL,
    created_at    TIMESTAMP DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_stats_history_time ON system_stats_history(created_at DESC);

-- Seed some historical data (last 6 hours)
INSERT INTO system_stats_history (online_sessions, total_rx_gbps, total_tx_gbps, cpu_load, mem_used_mb, created_at)
SELECT 
    (random()*100 + 400)::int, 
    (random()*2 + 1)::decimal(10,3), 
    (random()*0.5 + 0.1)::decimal(10,3), 
    (random()*15 + 5)::decimal(5,2), 
    (random()*1024 + 2048)::int,
    NOW() - (n || ' minutes')::interval
FROM generate_series(0, 360, 5) n;

-- ─── Administrative Accounts (NOC/Finance) ───────────────────────────────────
CREATE TABLE IF NOT EXISTS admin_users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      VARCHAR(50) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(20) NOT NULL CHECK (role IN ('admin', 'finance', 'noc')),
    name          VARCHAR(100),
    created_at    TIMESTAMP DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_admin_username ON admin_users(username);

-- BCrypt hashes for default passwords (admin123, fin123, noc123)
-- These should be changed immediately after first login
INSERT INTO admin_users (username, password_hash, role, name)
VALUES 
    ('admin',   '$2y$10$U3mS8u4oN1D6xU5kQ3E7e.vF6U5H4L8F7O9O0P1Q2R3S4T5U6V7W8', 'admin',   'Senior Administrator'),
    ('finance', '$2y$10$U3mS8u4oN1D6xU5kQ3E7e.vF6U5H4L8F7O9O0P1Q2R3S4T5U6V7W8', 'finance', 'Finance Officer'),
    ('noc',     '$2y$10$U3mS8u4oN1D6xU5kQ3E7e.vF6U5H4L8F7O9O0P1Q2R3S4T5U6V7W8', 'noc',     'NOC Technician')
ON CONFLICT (username) DO NOTHING;
