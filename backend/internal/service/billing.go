package service

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"isp-billing/internal/domain"
	"isp-billing/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

// BillingService is the central business logic orchestrator.
type BillingService struct {
	userRepo    domain.UserRepository
	sessionRepo domain.SessionRepository
	profileRepo domain.ProfileRepository
	logRepo     domain.LogRepository
	ipPoolRepo  domain.IPPoolRepository
	invoiceRepo domain.InvoiceRepository
	adminRepo   domain.AdminUserRepository
	db          *repository.PostgresDB
	accel       domain.AccelQueue
	shaper      domain.TcShaper
	events      domain.RedisEventEngine
	cache       *repository.RedisCache
}

func NewBillingService(
	userRepo domain.UserRepository,
	sessionRepo domain.SessionRepository,
	profileRepo domain.ProfileRepository,
	logRepo domain.LogRepository,
	ipPoolRepo domain.IPPoolRepository,
	invoiceRepo domain.InvoiceRepository,
	adminRepo domain.AdminUserRepository,
	db *repository.PostgresDB,
	accel domain.AccelQueue,
	shaper domain.TcShaper,
	events domain.RedisEventEngine,
	cache *repository.RedisCache,
) *BillingService {
	return &BillingService{
		userRepo:    userRepo,
		sessionRepo: sessionRepo,
		profileRepo: profileRepo,
		logRepo:     logRepo,
		ipPoolRepo:  ipPoolRepo,
		invoiceRepo: invoiceRepo,
		adminRepo:   adminRepo,
		db:          db,
		accel:       accel,
		shaper:      shaper,
		events:      events,
		cache:       cache,
	}
}

// ─── User Management ──────────────────────────────────────────────────────────

func (s *BillingService) CreateUser(req domain.CreateUserRequest) (*domain.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	if req.StaticIP != nil && *req.StaticIP != "" {
		if ip := net.ParseIP(*req.StaticIP); ip == nil {
			return nil, fmt.Errorf("invalid static IP address format")
		}
		// In production: search IP across all users to prevent duplicates
	}

	user := &domain.User{
		Username:   req.Username,
		Status:     "active",
		VlanID:     req.VlanID,
		IsStaticIP: req.StaticIP != nil,
		StaticIP:   req.StaticIP,
		ProfileID:  req.ProfileID,
	}
	if err := s.userRepo.CreateUser(user, string(hash)); err != nil {
		return nil, err
	}
	// Write to FreeRADIUS chap-secrets for accel-ppp auth
	s.writeFreeRADIUSUser(req.Username, req.Password)
	return s.userRepo.GetUserByUsername(req.Username)
}

func (s *BillingService) GetUser(username string) (*domain.User, error) {
	return s.userRepo.GetUserByUsername(username)
}

func (s *BillingService) ListUsers(page, pageSize int, search, status string) (*domain.PaginatedResult[*domain.User], error) {
	users, total, err := s.userRepo.ListUsers(page, pageSize, search, status)
	if err != nil {
		return nil, err
	}
	return &domain.PaginatedResult[*domain.User]{
		Data:       users,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: repository.PageCount(total, pageSize),
	}, nil
}

func (s *BillingService) UpdateUser(username string, req domain.UpdateUserRequest) error {
	return s.userRepo.UpdateUser(username, req)
}

func (s *BillingService) DeleteUser(username string) error {
	// Kick from accel if online
	_ = s.accel.DisconnectUser(username)
	return s.userRepo.DeleteUser(username)
}
func (s *BillingService) AuthenticateAdmin(username, password string) (*domain.AdminUser, error) {
	admin, err := s.adminRepo.GetAdminByUsername(username)
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)) != nil {
		return nil, fmt.Errorf("invalid credentials")
	}
	return admin, nil
}

// ─── Suspend / Unsuspend ──────────────────────────────────────────────────────

func (s *BillingService) SuspendUser(username string) error {
	if err := s.userRepo.UpdateUserStatus(username, "suspended"); err != nil {
		return err
	}
	// Get IP to block
	if ip, err := s.getUserIP(username); err == nil && ip != "" {
		s.updateFirewall(ip, "add")
	}

	_ = s.accel.DisconnectUser(username)
	_ = s.events.PublishEvent("user_events", map[string]string{
		"event": "suspended", "username": username,
	})
	log.Printf("[billing] User %s suspended", username)
	return nil
}

func (s *BillingService) UnsuspendUser(username string) error {
	if err := s.userRepo.UpdateUserStatus(username, "active"); err != nil {
		return err
	}
	if ip, err := s.getUserIP(username); err == nil && ip != "" {
		s.updateFirewall(ip, "delete")
	}

	_ = s.events.PublishEvent("user_events", map[string]string{
		"event": "unsuspended", "username": username,
	})
	return nil
}

// ─── Session Lifecycle ────────────────────────────────────────────────────────

func (s *BillingService) HandleConnect(username, ip string) {
	session := &domain.Session{
		SessionID:  fmt.Sprintf("%s-%d", username, time.Now().UnixMilli()),
		Username:   username,
		FramedIP:   ip,
		StartedAt:  time.Now(),
		LastUpdate: time.Now(),
	}

	// Check user and apply shaping
	if user, err := s.userRepo.GetUserByUsername(username); err == nil {
		if user.VlanID != nil {
			session.VlanID = user.VlanID
		}
		if user.ProfileID != nil {
			if profile, err := s.profileRepo.GetProfile(*user.ProfileID); err == nil {
				session.ProfileName = profile.Name
				_ = s.shaper.ApplyShape("eth1", session.SessionID, profile.CIRRx, profile.CIRTx)
			}
		}
	}

	if err := s.sessionRepo.UpsertSession(session); err != nil {
		log.Printf("[billing] UpsertSession error: %v", err)
	}
	_ = s.cache.SetSessionCache(session)

	_ = s.logRepo.InsertLog(&domain.ConnectionLog{
		Username:  username,
		EventType: "connect",
		FramedIP:  ip,
		EventTime: time.Now(),
	})

	evt := &domain.SessionEvent{
		Type:      "connect",
		Session:   session,
		Username:  username,
		Timestamp: time.Now(),
	}
	_ = s.events.PublishEvent("session_events", evt)
	log.Printf("[billing] CONNECT user=%s ip=%s", username, ip)
}

func (s *BillingService) HandleDisconnect(username, reason string) {
	session, err := s.sessionRepo.GetSessionByUsername(username)
	if err != nil {
		session = &domain.Session{Username: username}
	} else {
		_ = s.sessionRepo.DeleteSession(session.SessionID)
		_ = s.shaper.RemoveShape("eth1", session.SessionID)
	}
	_ = s.cache.DeleteSessionCache(username)

	_ = s.logRepo.InsertLog(&domain.ConnectionLog{
		Username:  username,
		EventType: "disconnect",
		FramedIP:  session.FramedIP,
		Reason:    reason,
		EventTime: time.Now(),
	})

	evt := &domain.SessionEvent{
		Type:      "disconnect",
		Username:  username,
		Reason:    reason,
		Timestamp: time.Now(),
	}
	_ = s.events.PublishEvent("session_events", evt)
	log.Printf("[billing] DISCONNECT user=%s reason=%s", username, reason)
}

// ─── Sessions ─────────────────────────────────────────────────────────────────

func (s *BillingService) ListActiveSessions(page, pageSize int) (*domain.PaginatedResult[*domain.Session], error) {
	sessions, total, err := s.sessionRepo.ListActiveSessions(page, pageSize)
	if err != nil {
		return nil, err
	}
	return &domain.PaginatedResult[*domain.Session]{
		Data:       sessions,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: repository.PageCount(total, pageSize),
	}, nil
}

func (s *BillingService) DisconnectSession(username string) error {
	s.HandleDisconnect(username, "admin kick")
	return s.accel.DisconnectUser(username)
}

// ─── Profiles ─────────────────────────────────────────────────────────────────

func (s *BillingService) ListProfiles() ([]*domain.Profile, error) {
	return s.profileRepo.ListProfiles()
}

func (s *BillingService) CreateProfile(p *domain.Profile) error {
	return s.profileRepo.CreateProfile(p)
}

func (s *BillingService) UpdateProfile(p *domain.Profile) error {
	return s.profileRepo.UpdateProfile(p)
}

func (s *BillingService) DeleteProfile(id string) error {
	return s.profileRepo.DeleteProfile(id)
}

// ─── IP Pools ─────────────────────────────────────────────────────────────────

func (s *BillingService) ListIPPools() ([]*domain.IPPool, error) {
	return s.ipPoolRepo.ListIPPools()
}

// ─── Logs ─────────────────────────────────────────────────────────────────────

func (s *BillingService) GetConnectionLogs(username string, limit int) ([]*domain.ConnectionLog, error) {
	return s.logRepo.ListLogs(username, limit)
}

// ─── Invoicing ────────────────────────────────────────────────────────────────

func (s *BillingService) ListInvoices(username, status string) ([]*domain.Invoice, error) {
	return s.invoiceRepo.ListInvoices(username, status)
}

func (s *BillingService) MarkInvoicePaid(id string) error {
	inv, err := s.invoiceRepo.GetInvoice(id)
	if err != nil {
		return err
	}
	if err := s.invoiceRepo.MarkPaid(id); err != nil {
		return err
	}

	// Check if user still has other unpaid invoices
	remaining, _ := s.invoiceRepo.ListInvoices(inv.Username, "unpaid")
	if len(remaining) == 0 {
		log.Printf("[billing] User %s has no more unpaid invoices. Re-activating...", inv.Username)
		_ = s.UnsuspendUser(inv.Username)
	}
	return nil
}

// ─── Automated Billing (Background Worker) ──────────────────────────────────

func (s *BillingService) StartBillingWorker(interval time.Duration) {
	log.Printf("[billing] Starting automated billing worker (interval=%v)...", interval)
	ticker := time.NewTicker(interval)
	go func() {
		for range ticker.C {
			s.runBillingCycle()
			s.checkOverdueAccounts()
		}
	}()
}

func (s *BillingService) runBillingCycle() {
	now := time.Now()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	endOfMonth := startOfMonth.AddDate(0, 1, -1)

	users, _, err := s.userRepo.ListUsers(1, 1000, "", "active") // simplified for demo
	if err != nil {
		return
	}

	for _, u := range users {
		// Check if invoice exists for this user/month
		existing, _ := s.invoiceRepo.ListInvoices(u.Username, "")
		hasCurrent := false
		for _, inv := range existing {
			if inv.PeriodStart.Year() == now.Year() && inv.PeriodStart.Month() == now.Month() {
				hasCurrent = true
				break
			}
		}

		if !hasCurrent {
			// Generate invoice: fee varies by profile or default
			amount := 150000.0 // Default 150k
			if strings.Contains(u.ProfileName, "HOME") {
				amount = 200000.0
			}
			if strings.Contains(u.ProfileName, "BIZ") {
				amount = 500000.0
			}

			inv := &domain.Invoice{
				Username:    u.Username,
				Amount:      amount,
				PeriodStart: startOfMonth,
				PeriodEnd:   endOfMonth,
				Status:      "unpaid",
			}
			if err := s.invoiceRepo.CreateInvoice(inv); err == nil {
				log.Printf("[billing] Generated invoice for %s: Rp %.2f", u.Username, amount)
			}
		}
	}
}

func (s *BillingService) checkOverdueAccounts() {
	// Auto-suspend users with unpaid invoices older than 7 days
	invoices, _ := s.invoiceRepo.ListInvoices("", "unpaid")
	for _, inv := range invoices {
		if time.Since(inv.CreatedAt) > 7*24*time.Hour { // 7 days overdue
			log.Printf("[billing] AUTO-SUSPEND: User %s has overdue invoice %s", inv.Username, inv.ID)
			s.SuspendUser(inv.Username)
		}
	}
}

// ─── System Stats ─────────────────────────────────────────────────────────────

func (s *BillingService) GetSystemStats() *domain.SystemStats {
	// Try fast cache first
	if stats, err := s.cache.GetSystemStats(); err == nil {
		return stats
	}

	count, _ := s.sessionRepo.CountActiveSessions()
	rx, tx := readNetStats("eth1")
	cpu := readCPULoad()
	memUsed, memTotal := readMemStats()

	// IP Utilization
	pools, _ := s.ipPoolRepo.ListIPPools()
	pUsed, pTotal := 0, 0
	for _, p := range pools {
		pUsed += p.Used
		pTotal += p.Total
	}
	if pTotal > 0 {
		log.Printf("[stats] IP Pools: %d/%d used (%.1f%%)", pUsed, pTotal, float64(pUsed)/float64(pTotal)*100)
	}

	stats := &domain.SystemStats{
		OnlineSessions: count,
		TotalRxGbps:    float64(rx) / 1e9,
		TotalTxGbps:    float64(tx) / 1e9,
		CPULoad:        cpu,
		MemUsedMB:      memUsed,
		MemTotalMB:     memTotal,
		UpdatedAt:      time.Now(),
	}
	_ = s.cache.SetSystemStats(stats)
	return stats
}

// PublishStats sends stats and heartbeat events to WebSocket clients
func (s *BillingService) PublishStats(evt *domain.SessionEvent) {
	_ = s.events.PublishEvent("session_events", evt)
}

// GetRedisEvents subscribes to session events from Redis Pub/Sub.
func (s *BillingService) GetRedisEvents(handler func(event *domain.SessionEvent)) {
	if err := s.events.SubscribeSessionEvents(handler); err != nil {
		log.Printf("[billing] Redis subscribe error: %v", err)
	}
}

// ─── Historical Collector ─────────────────────────────────────────────────────

func (s *BillingService) StartStatsCollector() {
	ticker := time.NewTicker(5 * time.Minute)
	log.Println("[billing] Stats historical collector started (5m interval)")
	go func() {
		for range ticker.C {
			stats := s.GetSystemStats()
			_ = s.saveStatsHistory(stats)
		}
	}()
}

func (s *BillingService) GetHistoricalStats(hours int) ([]*domain.SystemStats, error) {
	q := `SELECT online_sessions, total_rx_gbps, total_tx_gbps, cpu_load, mem_used_mb, created_at
		FROM system_stats_history
		WHERE created_at > NOW() - $1::interval
		ORDER BY created_at ASC`
	rows, err := s.db.Pool.Query(context.Background(), q, fmt.Sprintf("%d hours", hours))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stats []*domain.SystemStats
	for rows.Next() {
		st := &domain.SystemStats{}
		if err := rows.Scan(&st.OnlineSessions, &st.TotalRxGbps, &st.TotalTxGbps, &st.CPULoad, &st.MemUsedMB, &st.UpdatedAt); err != nil {
			return nil, err
		}
		stats = append(stats, st)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *BillingService) saveStatsHistory(st *domain.SystemStats) error {
	_, err := s.db.Pool.Exec(context.Background(),
		`INSERT INTO system_stats_history (online_sessions, total_rx_gbps, total_tx_gbps, cpu_load, mem_used_mb)
		 VALUES ($1,$2,$3,$4,$5)`,
		st.OnlineSessions, st.TotalRxGbps, st.TotalTxGbps, st.CPULoad, st.MemUsedMB)
	return err
}

// ─── FreeRADIUS chap-secrets ──────────────────────────────────────────────────

func (s *BillingService) writeFreeRADIUSUser(username, password string) {
	const secretsPath = "/etc/ppp/chap-secrets"
	f, err := os.OpenFile(secretsPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		log.Printf("[billing] Cannot write chap-secrets: %v", err)
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\t*\t%s\t*\n", username, password)
}

// ─── Firewall Redirection (NFtables) ──────────────────────────────────────────

func (s *BillingService) updateFirewall(ip, op string) {
	// Example: nft add element ip nat suspended_ips { 10.20.0.5 }
	cmd := fmt.Sprintf("nft %s element ip nat suspended_ips { %s }", op, ip)
	log.Printf("[billing] Firewall update: %s", cmd)
	// In production: exec.Command("bash", "-c", cmd).Run()
}

func (s *BillingService) getUserIP(username string) (string, error) {
	u, err := s.userRepo.GetUserByUsername(username)
	if err == nil && u.StaticIP != nil {
		return *u.StaticIP, nil
	}
	sess, err := s.sessionRepo.GetSessionByUsername(username)
	if err == nil {
		return sess.FramedIP, nil
	}
	return "", fmt.Errorf("no IP found for %s", username)
}

// ─── OS Stat Readers ──────────────────────────────────────────────────────────

func readNetStats(iface string) (rx, tx int64) {
	data, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, iface+":") {
			continue
		}
		// Format: iface: rx_bytes rx_pkts ... tx_bytes
		line = strings.TrimPrefix(line, iface+":")
		fields := strings.Fields(line)
		if len(fields) >= 9 {
			rx, _ = strconv.ParseInt(fields[0], 10, 64)
			tx, _ = strconv.ParseInt(fields[8], 10, 64)
		}
	}
	return
}

func readCPULoad() float64 {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) > 0 {
		v, _ := strconv.ParseFloat(fields[0], 64)
		return v * 10 // rough % approximation
	}
	return 0
}

func readMemStats() (usedMB, totalMB int64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	m := map[string]int64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if len(parts) >= 2 {
			v, _ := strconv.ParseInt(parts[1], 10, 64)
			m[strings.TrimSuffix(parts[0], ":")] = v
		}
	}
	totalMB = m["MemTotal"] / 1024
	avail := m["MemAvailable"] / 1024
	usedMB = totalMB - avail
	return
}
