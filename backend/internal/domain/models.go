package domain

import (
	"net"
	"time"
)

// ─── Core Entities ────────────────────────────────────────────────────────────

type User struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	PasswordHash string     `json:"-"`
	Status       string     `json:"status"` // active, suspended, expired
	VlanID       *int       `json:"vlan_id,omitempty"`
	IsStaticIP   bool       `json:"is_static_ip"`
	StaticIP     *string    `json:"static_ip,omitempty"`
	ProfileID    *string    `json:"profile_id,omitempty"`
	ProfileName  string     `json:"profile_name,omitempty"`
	ExpiredAt    *time.Time `json:"expired_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Profile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CIRRx     int64     `json:"cir_rx"` // in kbps
	CIRTx     int64     `json:"cir_tx"`
	MIRRx     int64     `json:"mir_rx"`
	MIRTx     int64     `json:"mir_tx"`
	BurstRx   int64     `json:"burst_rx"`
	BurstTx   int64     `json:"burst_tx"`
	PoolName  string    `json:"pool_name"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	SessionID   string    `json:"session_id"`
	Username    string    `json:"username"`
	FramedIP    string    `json:"framed_ip"`
	MacAddress  string    `json:"mac_address,omitempty"`
	VlanID      *int      `json:"vlan_id,omitempty"`
	Uptime      int       `json:"uptime"` // seconds
	RxBytes     int64     `json:"rx_bytes"`
	TxBytes     int64     `json:"tx_bytes"`
	RxRate      int64     `json:"rx_rate,omitempty"` // bps current
	TxRate      int64     `json:"tx_rate,omitempty"`
	StartedAt   time.Time `json:"started_at"`
	LastUpdate  time.Time `json:"last_update"`
	ProfileName string    `json:"profile_name,omitempty"`
}

type ConnectionLog struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	EventType string    `json:"event_type"` // connect, disconnect, flapping
	FramedIP  string    `json:"framed_ip,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	EventTime time.Time `json:"event_time"`
}

type Invoice struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	Amount      float64   `json:"amount"`
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	Status      string    `json:"status"` // unpaid, paid, overdue, cancelled
	PaidAt      *time.Time `json:"paid_at,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type IPPool struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Network   string `json:"network"`
	Gateway   string `json:"gateway"`
	DNS1      string `json:"dns1"`
	DNS2      string `json:"dns2"`
	Total     int    `json:"total"`
	Used      int    `json:"used"`
	Available int    `json:"available"`
}

type IPLease struct {
	IP        net.IP    `json:"-"`
	IPStr     string    `json:"ip"`
	PoolName  string    `json:"pool_name"`
	Username  string    `json:"username"`
	LeasedAt  time.Time `json:"leased_at"`
}

// ─── Events ───────────────────────────────────────────────────────────────────

type SessionEvent struct {
	Type      string    `json:"type"` // connect, disconnect, update
	Session   *Session  `json:"session,omitempty"`
	Username  string    `json:"username,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type SystemStats struct {
	OnlineSessions int     `json:"online_sessions"`
	TotalRxGbps    float64 `json:"total_rx_gbps"`
	TotalTxGbps    float64 `json:"total_tx_gbps"`
	CPULoad        float64 `json:"cpu_load"`
	MemUsedMB      int64   `json:"mem_used_mb"`
	MemTotalMB     int64   `json:"mem_total_mb"`
	Uptime         int64   `json:"uptime_seconds"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type AdminUser struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"` // admin, finance, noc
	Name         string    `json:"name"`
	CreatedAt    time.Time `json:"created_at"`
}

// ─── Requests / Responses ─────────────────────────────────────────────────────

type CreateUserRequest struct {
	Username  string  `json:"username"`
	Password  string  `json:"password"`
	ProfileID *string `json:"profile_id"`
	VlanID    *int    `json:"vlan_id"`
	StaticIP  *string `json:"static_ip"`
}

type UpdateUserRequest struct {
	Status    *string `json:"status"`
	ProfileID *string `json:"profile_id"`
	VlanID    *int    `json:"vlan_id"`
	StaticIP  *string `json:"static_ip"`
}

type PaginatedResult[T any] struct {
	Data       []T `json:"data"`
	Total      int `json:"total"`
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	TotalPages int `json:"total_pages"`
}

// ─── Repository Interfaces ────────────────────────────────────────────────────

type UserRepository interface {
	GetUserByUsername(username string) (*User, error)
	ListUsers(page, pageSize int, search, status string) ([]*User, int, error)
	CreateUser(user *User, passwordHash string) error
	UpdateUser(username string, req UpdateUserRequest) error
	UpdateUserStatus(username, status string) error
	DeleteUser(username string) error
}

type AdminUserRepository interface {
	GetAdminByUsername(username string) (*AdminUser, error)
	CreateAdmin(admin *AdminUser) error
	ListAdmins() ([]*AdminUser, error)
}

type SessionRepository interface {
	UpsertSession(session *Session) error
	DeleteSession(sessionID string) error
	GetSessionByUsername(username string) (*Session, error)
	ListActiveSessions(page, pageSize int) ([]*Session, int, error)
	CountActiveSessions() (int, error)
}

type ProfileRepository interface {
	ListProfiles() ([]*Profile, error)
	GetProfile(id string) (*Profile, error)
	CreateProfile(p *Profile) error
	UpdateProfile(p *Profile) error
	DeleteProfile(id string) error
}

type LogRepository interface {
	InsertLog(l *ConnectionLog) error
	ListLogs(username string, limit int) ([]*ConnectionLog, error)
}

type IPPoolRepository interface {
	ListIPPools() ([]*IPPool, error)
	GetIPPoolByName(name string) (*IPPool, error)
}

type InvoiceRepository interface {
	ListInvoices(username string, status string) ([]*Invoice, error)
	GetInvoice(id string) (*Invoice, error)
	CreateInvoice(inv *Invoice) error
	MarkPaid(id string) error
}

// ─── Service Interfaces ───────────────────────────────────────────────────────

type RedisEventEngine interface {
	PublishEvent(channel string, payload interface{}) error
	SubscribeSessionEvents(handler func(event *SessionEvent)) error
}

type AccelQueue interface {
	DisconnectUser(username string) error
	ReloadConfig() error
	ListSessions() ([]*Session, error)
	GetSessionByUsername(username string) (*Session, error)
	GetOnlineCount() (int, error)
}

type TcShaper interface {
	ApplyShape(iface, sessionID string, rxKbps, txKbps int64) error
	RemoveShape(iface, sessionID string) error
}
