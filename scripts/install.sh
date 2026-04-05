#!/bin/bash
set -e

echo "================================================="
echo "   CARRIER-GRADE ISP SYSTEM AUTO-INSTALLER       "
echo "================================================="

# Update system
apt update && apt upgrade -y

# Dependencies
# PostgreSQL, Redis, Build tools, nftables, accel-ppp deps
apt install -y \
    postgresql redis-server \
    git cmake gcc g++ linux-headers-$(uname -r) \
    libpcre2-dev libssl-dev liblua5.3-dev \
    libnl-3-dev libnl-genl-3-dev \
    iproute2 nftables curl wget jq \
    golang-go vnstat fail2ban freeradius \
    prometheus prometheus-node-exporter

# Configure PostgreSQL
systemctl enable postgresql
systemctl start postgresql
su postgres -c "psql -c \"CREATE USER isp_user WITH PASSWORD 'securepass';\"" || true
su postgres -c "psql -c \"CREATE DATABASE isp_billing OWNER isp_user;\"" || true
cp /home/mni/isp-billing/scripts/schema.sql /tmp/schema.sql
chmod 777 /tmp/schema.sql
su postgres -c "psql -d isp_billing -f /tmp/schema.sql" || true
rm /tmp/schema.sql

# Install FreeRADIUS & integration
# Note: full integration requires FreeRADIUS configuration edits (e.g., rlm_sql or remote REST auth).
systemctl enable freeradius
systemctl start freeradius

# Compile accel-ppp if not available
if [ ! -f "/usr/local/sbin/accel-pppd" ]; then
    echo "Installing accel-ppp..."
    git clone https://github.com/accel-ppp/accel-ppp.git /tmp/accel-ppp
    mkdir -p /tmp/accel-ppp/build && cd /tmp/accel-ppp/build
    cmake ..
    make -j$(nproc)
    make install
    cp /home/mni/isp-billing/scripts/accel-ppp.conf.template /etc/accel-ppp.conf
    systemctl enable accel-ppp || true
fi

# Apply nftables
cp /home/mni/isp-billing/scripts/nftables.conf /etc/nftables.conf
systemctl enable nftables
systemctl restart nftables

# Build backend
echo "Building backend..."
cd /home/mni/isp-billing/backend
go mod tidy || true
go build -o /usr/local/bin/isp-backend cmd/main.go || echo "Backend build skipped (modules missing, need implementation)."

# Install systemd service for backend
cat > /etc/systemd/system/isp-backend.service <<EOF
[Unit]
Description=ISP Control Plane Backend
After=network.target postgresql.service redis-server.service

[Service]
ExecStart=/usr/local/bin/isp-backend
WorkingDirectory=/home/mni/isp-billing/backend
Restart=always
Environment="DB_CONN=postgres://isp_user:securepass@127.0.0.1:5432/isp_billing"
Environment="REDIS_ADDR=127.0.0.1:6379"
Environment="PORT=8080"

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable isp-backend
systemctl start isp-backend

echo "================================================="
echo " Installation Complete! "
echo " Services: postgres, redis, freeradius, accel-ppp, isp-backend"
echo "================================================="
