package repository

import (
	"context"
	"fmt"
	"log"
	"math"
	"time"

	"isp-billing/internal/domain"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ─── Connection Pool ──────────────────────────────────────────────────────────

type PostgresDB struct {
	Pool *pgxpool.Pool
}

func NewPostgresDB(connStr string) *PostgresDB {
	config, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		log.Fatalf("Unable to parse DB config: %v", err)
	}
	config.MaxConns = 30
	config.MinConns = 5
	config.MaxConnLifetime = 30 * time.Minute
	config.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		log.Fatalf("Unable to connect to database: %v", err)
	}

	if err := pool.Ping(context.Background()); err != nil {
		log.Fatalf("Database unreachable: %v", err)
	}
	log.Println("PostgreSQL connected (pool max=30)")
	return &PostgresDB{Pool: pool}
}

// ─── User Repository ──────────────────────────────────────────────────────────

type UserRepo struct{ db *PostgresDB }

func NewUserRepository(db *PostgresDB) domain.UserRepository {
	return &UserRepo{db: db}
}

func (r *UserRepo) GetUserByUsername(username string) (*domain.User, error) {
	q := `
		SELECT u.id, u.username, u.status, u.vlan_id, u.is_static_ip,
		       u.static_ip::text, u.profile_id::text, p.name,
		       u.expired_at, u.created_at, u.updated_at
		FROM users u
		LEFT JOIN profiles p ON p.id = u.profile_id
		WHERE u.username = $1`

	row := r.db.Pool.QueryRow(context.Background(), q, username)
	u := &domain.User{}
	var profileID, profileName, staticIP *string
	err := row.Scan(&u.ID, &u.Username, &u.Status, &u.VlanID,
		&u.IsStaticIP, &staticIP, &profileID, &profileName,
		&u.ExpiredAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	u.StaticIP = staticIP
	u.ProfileID = profileID
	if profileName != nil {
		u.ProfileName = *profileName
	}
	return u, nil
}

func (r *UserRepo) ListUsers(page, pageSize int, search, status string) ([]*domain.User, int, error) {
	offset := (page - 1) * pageSize
	args := []interface{}{pageSize, offset}
	where := "WHERE 1=1"
	i := 3
	if search != "" {
		where += fmt.Sprintf(" AND u.username ILIKE $%d", i)
		args = append(args, "%"+search+"%")
		i++
	}
	if status != "" {
		where += fmt.Sprintf(" AND u.status = $%d", i)
		args = append(args, status)
		i++
	}

	q := fmt.Sprintf(`
		SELECT u.id, u.username, u.status, u.vlan_id, u.is_static_ip,
		       u.static_ip::text, u.profile_id::text, p.name,
		       u.expired_at, u.created_at, u.updated_at
		FROM users u LEFT JOIN profiles p ON p.id = u.profile_id
		%s ORDER BY u.created_at DESC LIMIT $1 OFFSET $2`, where)

	rows, err := r.db.Pool.Query(context.Background(), q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var users []*domain.User
	for rows.Next() {
		u := &domain.User{}
		var profileID, profileName, staticIP *string
		if err := rows.Scan(&u.ID, &u.Username, &u.Status, &u.VlanID,
			&u.IsStaticIP, &staticIP, &profileID, &profileName,
			&u.ExpiredAt, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, 0, err
		}
		u.StaticIP = staticIP
		u.ProfileID = profileID
		if profileName != nil {
			u.ProfileName = *profileName
		}
		users = append(users, u)
	}

	// Count
	cq := fmt.Sprintf("SELECT COUNT(*) FROM users u %s", where)
	cargs := args[2:] // skip LIMIT/OFFSET
	var total int
	r.db.Pool.QueryRow(context.Background(), cq, cargs...).Scan(&total)

	return users, total, nil
}

func (r *UserRepo) CreateUser(user *domain.User, passwordHash string) error {
	q := `INSERT INTO users (username, password_hash, status, vlan_id, is_static_ip, static_ip, profile_id, expired_at)
	      VALUES ($1, $2, $3, $4, $5, $6::inet, $7::uuid, $8)`
	_, err := r.db.Pool.Exec(context.Background(), q,
		user.Username, passwordHash, user.Status,
		user.VlanID, user.IsStaticIP, user.StaticIP, user.ProfileID, user.ExpiredAt)
	return err
}

func (r *UserRepo) UpdateUser(username string, req domain.UpdateUserRequest) error {
	q := `UPDATE users SET
		status    = COALESCE($1, status),
		profile_id = COALESCE($2::uuid, profile_id),
		vlan_id   = COALESCE($3, vlan_id),
		static_ip = COALESCE($4::inet, static_ip),
		updated_at = NOW()
		WHERE username = $5`
	_, err := r.db.Pool.Exec(context.Background(), q,
		req.Status, req.ProfileID, req.VlanID, req.StaticIP, username)
	return err
}

func (r *UserRepo) UpdateUserStatus(username, status string) error {
	_, err := r.db.Pool.Exec(context.Background(),
		"UPDATE users SET status=$1, updated_at=NOW() WHERE username=$2", status, username)
	return err
}

func (r *UserRepo) DeleteUser(username string) error {
	_, err := r.db.Pool.Exec(context.Background(),
		"DELETE FROM users WHERE username=$1", username)
	return err
}

// ─── Session Repository ───────────────────────────────────────────────────────

type SessionRepo struct{ db *PostgresDB }

func NewSessionRepository(db *PostgresDB) domain.SessionRepository {
	return &SessionRepo{db: db}
}

func (r *SessionRepo) UpsertSession(s *domain.Session) error {
	q := `INSERT INTO active_sessions
		(session_id, username, framed_ip, mac_address, vlan_id, uptime, rx_bytes, tx_bytes, started_at, last_update)
		VALUES ($1, $2, $3::inet, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (session_id) DO UPDATE SET
		  uptime=$6, rx_bytes=$7, tx_bytes=$8, last_update=NOW()`
	_, err := r.db.Pool.Exec(context.Background(), q,
		s.SessionID, s.Username, s.FramedIP, s.MacAddress, s.VlanID,
		s.Uptime, s.RxBytes, s.TxBytes, s.StartedAt)
	return err
}

func (r *SessionRepo) DeleteSession(sessionID string) error {
	_, err := r.db.Pool.Exec(context.Background(),
		"DELETE FROM active_sessions WHERE session_id=$1", sessionID)
	return err
}

func (r *SessionRepo) GetSessionByUsername(username string) (*domain.Session, error) {
	q := `SELECT session_id, username, framed_ip::text, COALESCE(mac_address::text, ''),
		vlan_id, uptime, rx_bytes, tx_bytes, started_at, last_update
		FROM active_sessions WHERE username=$1 LIMIT 1`
	row := r.db.Pool.QueryRow(context.Background(), q, username)
	s := &domain.Session{}
	err := row.Scan(&s.SessionID, &s.Username, &s.FramedIP, &s.MacAddress,
		&s.VlanID, &s.Uptime, &s.RxBytes, &s.TxBytes, &s.StartedAt, &s.LastUpdate)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *SessionRepo) ListActiveSessions(page, pageSize int) ([]*domain.Session, int, error) {
	offset := (page - 1) * pageSize
	q := `SELECT s.session_id, s.username, s.framed_ip::text, COALESCE(s.mac_address::text, ''),
		s.vlan_id, s.uptime, s.rx_bytes, s.tx_bytes, s.started_at, s.last_update,
		COALESCE(p.name,'')
		FROM active_sessions s
		LEFT JOIN users u ON u.username=s.username
		LEFT JOIN profiles p ON p.id=u.profile_id
		ORDER BY s.started_at DESC LIMIT $1 OFFSET $2`
	rows, err := r.db.Pool.Query(context.Background(), q, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var sessions []*domain.Session
	for rows.Next() {
		s := &domain.Session{}
		if err := rows.Scan(&s.SessionID, &s.Username, &s.FramedIP, &s.MacAddress,
			&s.VlanID, &s.Uptime, &s.RxBytes, &s.TxBytes, &s.StartedAt, &s.LastUpdate, &s.ProfileName); err != nil {
			return nil, 0, err
		}
		sessions = append(sessions, s)
	}

	var total int
	r.db.Pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM active_sessions").Scan(&total)
	return sessions, total, nil
}

func (r *SessionRepo) CountActiveSessions() (int, error) {
	var count int
	err := r.db.Pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM active_sessions").Scan(&count)
	return count, err
}

// ─── Profile Repository ───────────────────────────────────────────────────────

type ProfileRepo struct{ db *PostgresDB }

func NewProfileRepository(db *PostgresDB) domain.ProfileRepository {
	return &ProfileRepo{db: db}
}

func (r *ProfileRepo) ListProfiles() ([]*domain.Profile, error) {
	rows, err := r.db.Pool.Query(context.Background(),
		`SELECT id::text, name, cir_rx, cir_tx, mir_rx, mir_tx,
		COALESCE(burst_rx,0), COALESCE(burst_tx,0), COALESCE(pool_name,''), created_at
		FROM profiles ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var profiles []*domain.Profile
	for rows.Next() {
		p := &domain.Profile{}
		rows.Scan(&p.ID, &p.Name, &p.CIRRx, &p.CIRTx, &p.MIRRx, &p.MIRTx,
			&p.BurstRx, &p.BurstTx, &p.PoolName, &p.CreatedAt)
		profiles = append(profiles, p)
	}
	return profiles, nil
}

func (r *ProfileRepo) GetProfile(id string) (*domain.Profile, error) {
	p := &domain.Profile{}
	err := r.db.Pool.QueryRow(context.Background(),
		`SELECT id::text, name, cir_rx, cir_tx, mir_rx, mir_tx,
		COALESCE(burst_rx,0), COALESCE(burst_tx,0), COALESCE(pool_name,''), created_at
		FROM profiles WHERE id=$1::uuid`, id).
		Scan(&p.ID, &p.Name, &p.CIRRx, &p.CIRTx, &p.MIRRx, &p.MIRTx,
			&p.BurstRx, &p.BurstTx, &p.PoolName, &p.CreatedAt)
	return p, err
}

func (r *ProfileRepo) CreateProfile(p *domain.Profile) error {
	_, err := r.db.Pool.Exec(context.Background(),
		`INSERT INTO profiles (name, cir_rx, cir_tx, mir_rx, mir_tx, burst_rx, burst_tx, pool_name)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		p.Name, p.CIRRx, p.CIRTx, p.MIRRx, p.MIRTx, p.BurstRx, p.BurstTx, p.PoolName)
	return err
}

func (r *ProfileRepo) UpdateProfile(p *domain.Profile) error {
	_, err := r.db.Pool.Exec(context.Background(),
		`UPDATE profiles SET name=$1, cir_rx=$2, cir_tx=$3, mir_rx=$4, mir_tx=$5,
		burst_rx=$6, burst_tx=$7, pool_name=$8 WHERE id=$9::uuid`,
		p.Name, p.CIRRx, p.CIRTx, p.MIRRx, p.MIRTx, p.BurstRx, p.BurstTx, p.PoolName, p.ID)
	return err
}

func (r *ProfileRepo) DeleteProfile(id string) error {
	_, err := r.db.Pool.Exec(context.Background(),
		"DELETE FROM profiles WHERE id=$1::uuid", id)
	return err
}

// ─── Log Repository ───────────────────────────────────────────────────────────

type LogRepo struct{ db *PostgresDB }

func NewLogRepository(db *PostgresDB) domain.LogRepository {
	return &LogRepo{db: db}
}

func (r *LogRepo) InsertLog(l *domain.ConnectionLog) error {
	_, err := r.db.Pool.Exec(context.Background(),
		`INSERT INTO connection_logs (username, event_type, framed_ip, reason, event_time)
		VALUES ($1, $2, $3::inet, $4, $5)`,
		l.Username, l.EventType, l.FramedIP, l.Reason, l.EventTime)
	return err
}

func (r *LogRepo) ListLogs(username string, limit int) ([]*domain.ConnectionLog, error) {
	q := `SELECT id::text, username, event_type, COALESCE(framed_ip::text,''), COALESCE(reason,''), event_time
		FROM connection_logs`
	args := []interface{}{}
	if username != "" {
		q += " WHERE username=$1"
		args = append(args, username)
	}
	q += fmt.Sprintf(" ORDER BY event_time DESC LIMIT $%d", len(args)+1)
	args = append(args, limit)

	rows, err := r.db.Pool.Query(context.Background(), q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []*domain.ConnectionLog
	for rows.Next() {
		l := &domain.ConnectionLog{}
		rows.Scan(&l.ID, &l.Username, &l.EventType, &l.FramedIP, &l.Reason, &l.EventTime)
		logs = append(logs, l)
	}
	return logs, nil
}

// ─── IP Pool Repository ───────────────────────────────────────────────────────

type IPPoolRepo struct{ db *PostgresDB }

func NewIPPoolRepository(db *PostgresDB) domain.IPPoolRepository {
	return &IPPoolRepo{db: db}
}

func (r *IPPoolRepo) ListIPPools() ([]*domain.IPPool, error) {
	rows, err := r.db.Pool.Query(context.Background(),
		`SELECT id::text, name, network::text, gateway::text,
		COALESCE(dns1::text,'8.8.8.8'), COALESCE(dns2::text,'8.8.4.4'),
		total_ips, used_ips FROM ip_pools ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pools []*domain.IPPool
	for rows.Next() {
		p := &domain.IPPool{}
		rows.Scan(&p.ID, &p.Name, &p.Network, &p.Gateway, &p.DNS1, &p.DNS2, &p.Total, &p.Used)
		p.Available = p.Total - p.Used
		pools = append(pools, p)
	}
	return pools, nil
}

func (r *IPPoolRepo) GetIPPoolByName(name string) (*domain.IPPool, error) {
	p := &domain.IPPool{}
	err := r.db.Pool.QueryRow(context.Background(),
		`SELECT id::text, name, network::text, gateway::text,
		COALESCE(dns1::text,'8.8.8.8'), COALESCE(dns2::text,'8.8.4.4'),
		total_ips, used_ips FROM ip_pools WHERE name=$1`, name).
		Scan(&p.ID, &p.Name, &p.Network, &p.Gateway, &p.DNS1, &p.DNS2, &p.Total, &p.Used)
	if err != nil {
		return nil, err
	}
	p.Available = p.Total - p.Used
	return p, nil
}

// ─── Invoice Repository ───────────────────────────────────────────────────────

type InvoiceRepo struct{ db *PostgresDB }

func NewInvoiceRepository(db *PostgresDB) domain.InvoiceRepository {
	return &InvoiceRepo{db: db}
}

func (r *InvoiceRepo) ListInvoices(username string, status string) ([]*domain.Invoice, error) {
	q := `SELECT id::text, username, amount, period_start, period_end, status, paid_at, created_at
		FROM invoices WHERE 1=1`
	args := []interface{}{}
	i := 1
	if username != "" {
		q += fmt.Sprintf(" AND username=$%d", i)
		args = append(args, username)
		i++
	}
	if status != "" {
		q += fmt.Sprintf(" AND status=$%d", i)
		args = append(args, status)
		i++
	}
	q += " ORDER BY created_at DESC"

	rows, err := r.db.Pool.Query(context.Background(), q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var invs []*domain.Invoice
	for rows.Next() {
		inv := &domain.Invoice{}
		rows.Scan(&inv.ID, &inv.Username, &inv.Amount, &inv.PeriodStart, &inv.PeriodEnd, &inv.Status, &inv.PaidAt, &inv.CreatedAt)
		invs = append(invs, inv)
	}
	return invs, nil
}

func (r *InvoiceRepo) GetInvoice(id string) (*domain.Invoice, error) {
	inv := &domain.Invoice{}
	err := r.db.Pool.QueryRow(context.Background(),
		`SELECT id::text, username, amount, period_start, period_end, status, paid_at, created_at
		FROM invoices WHERE id=$1::uuid`, id).
		Scan(&inv.ID, &inv.Username, &inv.Amount, &inv.PeriodStart, &inv.PeriodEnd, &inv.Status, &inv.PaidAt, &inv.CreatedAt)
	return inv, err
}

func (r *InvoiceRepo) CreateInvoice(inv *domain.Invoice) error {
	_, err := r.db.Pool.Exec(context.Background(),
		`INSERT INTO invoices (username, amount, period_start, period_end, status)
		VALUES ($1, $2, $3, $4, $5)`,
		inv.Username, inv.Amount, inv.PeriodStart, inv.PeriodEnd, inv.Status)
	return err
}

func (r *InvoiceRepo) MarkPaid(id string) error {
	_, err := r.db.Pool.Exec(context.Background(),
		"UPDATE invoices SET status='paid', paid_at=NOW() WHERE id=$1::uuid", id)
	return err
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func PageCount(total, pageSize int) int {
	return int(math.Ceil(float64(total) / float64(pageSize)))
}

// ─── Admin User Repository ───────────────────────────────────────────────────

type AdminRepo struct{ db *PostgresDB }

func NewAdminUserRepository(db *PostgresDB) domain.AdminUserRepository {
	return &AdminRepo{db: db}
}

func (r *AdminRepo) GetAdminByUsername(username string) (*domain.AdminUser, error) {
	q := `SELECT id, username, password_hash, role, name, created_at
	      FROM admin_users WHERE username = $1`
	row := r.db.Pool.QueryRow(context.Background(), q, username)
	a := &domain.AdminUser{}
	err := row.Scan(&a.ID, &a.Username, &a.PasswordHash, &a.Role, &a.Name, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (r *AdminRepo) CreateAdmin(admin *domain.AdminUser) error {
	q := `INSERT INTO admin_users (username, password_hash, role, name)
	      VALUES ($1, $2, $3, $4)`
	_, err := r.db.Pool.Exec(context.Background(), q,
		admin.Username, admin.PasswordHash, admin.Role, admin.Name)
	return err
}

func (r *AdminRepo) ListAdmins() ([]*domain.AdminUser, error) {
	q := `SELECT id, username, password_hash, role, name, created_at
	      FROM admin_users ORDER BY created_at DESC`
	rows, err := r.db.Pool.Query(context.Background(), q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var admins []*domain.AdminUser
	for rows.Next() {
		a := &domain.AdminUser{}
		if err := rows.Scan(&a.ID, &a.Username, &a.PasswordHash, &a.Role, &a.Name, &a.CreatedAt); err != nil {
			return nil, err
		}
		admins = append(admins, a)
	}
	return admins, nil
}
