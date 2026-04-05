# Carrier-Grade ISP Billing & PPPoE Management
Linux Debian | accel-ppp | Golang | React | PostgreSQL | Redis

## Overview
This platform acts as an open-source BRAS (Broadband Remote Access Server). It integrates the power of `accel-ppp` for high-performance PPPoE aggregation, a High-Performance Golang Control Plane for dynamic config and real-time logic, and a modern React NOC dashboard.

### Core Components
1. **accel-ppp**: The data plane engine handling PPPoE signaling and data encapsulation.
2. **Golang Control Plane**: The brain. Manages database, API, pushes config to accel-ppp via CLI (TCP 2001) or CoA, and listens to RADIUS/syslog.
3. **Redis Pub/Sub**: Event bus for real-time traffic spikes and session flappings.
4. **PostgreSQL**: Source of truth (Users, IPs, Bandwidth Profiles).
5. **Tc (HTB + fq_codel)**: Handled by accel-ppp `[shaper]` + top-level TC scripts.

## Directory Structure
The workspace generated in `/home/mni/isp-billing`:

```text
/home/mni/isp-billing/
├── backend/                  # Golang Control Plane
│   ├── go.mod                # Go module definition
│   ├── cmd/
│   │   └── main.go           # Application entrypoint
│   └── internal/
│       ├── api/              # HTTP routers & handlers (REST + WebSocket)
│       ├── config/           # Environment and DB config
│       ├── domain/           # Core structures (User, Session, VLAN)
│       ├── pppoe/            # accel-ppp CLI client, Tc shaper integration
│       ├── repository/       # Postgres + Redis DB logic
│       └── service/          # Business logic (Billing, Session mgmt)
├── frontend/                 # React + Tailwind Dashboard
│   ├── package.json
│   ├── src/
│   │   ├── components/       # UI Components (Tables, Charts)
│   │   └── pages/            # Dashboard, Users, Monitoring
├── scripts/                  # Data plane & OS scripts
│   ├── install.sh            # Auto-installer (Postgres, Redis, accel, go)
│   ├── schema.sql            # Postgres database structure
│   ├── tc-shaping.sh         # Base HTB + fq_codel rules
│   ├── nftables.conf         # Security, rules, and NAT
│   └── accel-ppp.conf.template # Highly optimized accel config
└── deploy/                   # systemd, exporter, fail2ban configs
```

## Setup & Demo

To setup your server to be an ISP node run:
```bash
chmod +x /home/mni/isp-billing/scripts/install.sh
sudo /home/mni/isp-billing/scripts/install.sh
```

## Golang Core (Clean Architecture Example)

The backend uses a clean architecture for scale. For example, to gracefully interact with `accel-ppp` without restart, we connect to its CLI socket using `telnet` module (TCP 2001):

**`internal/pppoe/accel.go`**:
```go
package pppoe

import (
	"fmt"
	"net"
)

type AccelCLI struct {
	Addr string
}

// Disconnect gracefully kicks out a user directly from Kernel via accel-ppp
func (a *AccelCLI) Disconnect(username string) error {
	conn, err := net.Dial("tcp", a.Addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	cmd := fmt.Sprintf("terminate user %s\n", username)
	_, err = conn.Write([]byte(cmd))
	return err
}
```

## Event Streaming Architecture
Instead of constantly polling `/var/log`, `accel-ppp` is configured to log session start/stop in `syslog` or `local DB (redis)`. Redis Pub/Sub channels push `connect/disconnect` streams immediately into a Golang WebSocket Hub. 

Your React Dashboard listens to `wss://your-domain/api/v1/stream` and gets sub-10ms latency updates.

## High Availability & IP Pooling
IP blocks are managed in PostgreSQL. When Golang provisions a new user via API, it checks PostgreSQL, maps an IP to the username, and pushes a FreeRADIUS reply (or writes to `chap-secrets`) with `Framed-IP-Address`.

For VRRP: Keepalived moves the virtual gateway IP. accel-ppp sessions will drop unless synced, but with `Radius CoA`, Golang ensures state is re-established seamlessly.
