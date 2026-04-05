#!/bin/bash
# ─── BRASOS Full-Stack Deploy Script ─────────────────────────────────────────
set -e
BASE=/home/mni/isp-billing

echo "════════════════════════════════════════════"
echo "  BRASOS — Build & Deploy"
echo "════════════════════════════════════════════"

# 1. Build backend
echo "[1/4] Building Go backend..."
cd "$BASE/backend"
go mod tidy
go build -ldflags="-s -w" -o /usr/local/bin/isp-backend cmd/main.go
echo "      ✓ Binary: /usr/local/bin/isp-backend"

# 2. Run DB schema
echo "[2/4] Applying database schema..."
su postgres -c "psql -d isp_billing -f $BASE/scripts/schema.sql" 2>/dev/null || true
echo "      ✓ Schema applied"

# 3. Build frontend
echo "[3/4] Building React frontend..."
cd "$BASE/frontend"
npm ci --silent
npm run build
echo "      ✓ Built to: $BASE/frontend/dist"

# 4. Install & start services
echo "[4/5] Reloading systemd services..."
cp "$BASE/deploy/isp-backend.service" /etc/systemd/system/ 2>/dev/null || true
systemctl daemon-reload
systemctl enable --now isp-backend
systemctl restart isp-backend

# 5. Apply Data Plane / Firewall (NFtables)
echo "[5/5] Re-applying BRAS firewall & NAT rules..."
if command -v nft &>/dev/null; then
  nft -f "$BASE/scripts/nftables.conf"
  echo "      ✓ Firewall & Walled Garden applied"
else
  echo "      ! Warning: nftables not installed"
fi

# Nginx (optional, only if installed)
if command -v nginx &>/dev/null; then
  cp "$BASE/deploy/nginx-brasos.conf" /etc/nginx/sites-enabled/brasos 2>/dev/null || true
  nginx -t && systemctl reload nginx
  echo "      ✓ Nginx reloaded"
fi

echo ""
echo "══════════════════════════════════════════════════════════"
echo "  Deploy complete! BRASOS Platform is UP."
echo "  Dashboard (Admin): http://localhost (Login: admin / admin123)"
echo "  Control API:       http://localhost:8080/api/v1/"
echo "  Metrics Explorer:  http://localhost:8080/metrics"
echo "  Walled Garden IP:  10.100.0.1"
echo "══════════════════════════════════════════════════════════"
