package radius

import (
	"log"
	"net"
	"time"

	"isp-billing/internal/service"
)

// Server is a placeholder for a high-performance RADIUS AAA server in Go.
// Real production would use: github.com/layeh/radius or similar.
type Server struct {
	billing *service.BillingService
	port    int
	secret  string
}

func NewRadiusServer(billing *service.BillingService, port int, secret string) *Server {
	return &Server{
		billing: billing,
		port:    port,
		secret:  secret,
	}
}

// Start opens UDP ports for Authentication (1812) and Accounting (1813).
// In this carrier-grade skeleton, we listen but do not process full RADIUS packets
// without the actual library. Instead, we show the orchestration logic.
func (s *Server) Start() {
	log.Printf("[radius] Starting RADIUS Auth/Acct service on port %d...", s.port)

	// Auth (1812)
	go s.listenUDP(s.port, "AUTH")
	// Acct (1813)
	go s.listenUDP(s.port+1, "ACCT")
}

func (s *Server) listenUDP(port int, typ string) {
	addr := net.UDPAddr{
		Port: port,
		IP:   net.ParseIP("0.0.0.0"),
	}
	conn, err := net.ListenUDP("udp", &addr)
	if err != nil {
		log.Printf("[radius] Error listening on port %d: %v", port, err)
		return
	}
	defer conn.Close()

	buf := make([]byte, 2048)
	for {
		_, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			log.Printf("[radius] Error reading: %v", err)
			continue
		}

		// LOGIC FOR AUTH:
		// 1. Extract Username/Password from Attributes
		// 2. Query billingSvc: user, err := s.billing.GetUser(username)
		// 3. Check status: if user.Status != "active" { Reject }
		// 4. Verify password: if !bcrypt.Compare(user.Password, pass) { Reject }
		// 5. Send Access-Accept with Profile-specific attributes (VLAN, Speed-Limit)

		if typ == "AUTH" {
			log.Printf("[radius] AUTH_REQ <- %v user=???", remoteAddr)
		} else {
			// LOGIC FOR ACCT:
			// 1. Extract Status-Type (Start, Stop, Interim)
			// 2. Extract Username, IP, Bytes
			// 3. Status == Start: s.billing.HandleConnect(...)
			// 4. Status == Stop: s.billing.HandleDisconnect(...)
			// 5. Status == Interim: s.billing.UpdateStats(...)

			log.Printf("[radius] ACCT_REQ <- %v type=??? user=???", remoteAddr)
		}

		// Small delay to prevent tight loop in this skeleton
		time.Sleep(10 * time.Millisecond)
	}
}
