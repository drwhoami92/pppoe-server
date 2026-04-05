package pppoe

import (
	"bufio"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"isp-billing/internal/domain"
	"isp-billing/internal/service"
)

// accel-ppp syslog log format (when logging to file or syslog):
//   Apr  4 10:23:01 bras accel-ppp[1234]: pppoe: username connected with ip 10.10.0.5

var (
	reConnect    = regexp.MustCompile(`accel-ppp.*: pppoe: (.+) connected.+ip (\S+)`)
	reDisconnect = regexp.MustCompile(`accel-ppp.*: pppoe: (.+) disconnected`)
	reFlap       = regexp.MustCompile(`accel-ppp.*: pppoe: (.+) session restart`)
)

const accelLogPath = "/var/log/accel-ppp/accel-ppp.log"

// StartLogWatcher tails the accel-ppp log file and triggers billing events.
// Falls back to a simulated ticker if the log file does not exist.
func StartLogWatcher(billingSvc *service.BillingService) {
	log.Println("[watcher] Starting accel-ppp log watcher...")

	if _, err := os.Stat(accelLogPath); os.IsNotExist(err) {
		log.Printf("[watcher] Log file not found at %s — running in simulation mode", accelLogPath)
		runSimulator(billingSvc)
		return
	}

	tailLog(billingSvc)
}

// tailLog opens the log file and reads new lines continuously (like `tail -f`).
func tailLog(billingSvc *service.BillingService) {
	f, err := os.Open(accelLogPath)
	if err != nil {
		log.Printf("[watcher] Cannot open log: %v", err)
		return
	}
	defer f.Close()

	// Seek to end
	f.Seek(0, 2)
	reader := bufio.NewReader(f)

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		line = strings.TrimSpace(line)
		parseLine(billingSvc, line)
	}
}

func parseLine(billingSvc *service.BillingService, line string) {
	if m := reConnect.FindStringSubmatch(line); m != nil {
		username, ip := m[1], m[2]
		log.Printf("[watcher] CONNECT user=%s ip=%s", username, ip)
		billingSvc.HandleConnect(username, ip)
	} else if m := reDisconnect.FindStringSubmatch(line); m != nil {
		username := m[1]
		log.Printf("[watcher] DISCONNECT user=%s", username)
		billingSvc.HandleDisconnect(username, "session terminated")
	} else if m := reFlap.FindStringSubmatch(line); m != nil {
		username := m[1]
		log.Printf("[watcher] FLAPPING user=%s", username)
		billingSvc.HandleDisconnect(username, "flapping")
	}
}

// runSimulator generates fake connect/disconnect events for dev/staging.
func runSimulator(billingSvc *service.BillingService) {
	testUsers := []struct{ name, ip string }{
		{"demo_user_01", "10.10.0.101"},
		{"demo_user_02", "10.10.0.102"},
		{"demo_user_03", "10.10.0.103"},
	}

	for _, u := range testUsers {
		billingSvc.HandleConnect(u.name, u.ip)
	}

	ticker := time.NewTicker(30 * time.Second)
	i := 0
	for range ticker.C {
		u := testUsers[i%len(testUsers)]
		if i%2 == 0 {
			billingSvc.HandleDisconnect(u.name, "timeout")
		} else {
			billingSvc.HandleConnect(u.name, u.ip)
		}

		billingSvc.PublishStats(&domain.SessionEvent{
			Type:      "heartbeat",
			Timestamp: time.Now(),
		})
		i++
	}
}
