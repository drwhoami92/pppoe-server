package pppoe

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"isp-billing/internal/domain"
	"isp-billing/internal/repository"
)

// ─── AccelCLI → TCP 2001 ─────────────────────────────────────────────────────

type AccelCLI struct {
	Addr string
}

func NewAccelPPPQueue() domain.AccelQueue {
	return &AccelCLI{Addr: "127.0.0.1:2001"}
}

func (a *AccelCLI) send(cmd string) (string, error) {
	conn, err := net.DialTimeout("tcp", a.Addr, 3*time.Second)
	if err != nil {
		return "", fmt.Errorf("accel-ppp CLI unreachable: %w", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))

	// Read banner
	reader := bufio.NewReader(conn)
	builder := &strings.Builder{}

	// Send command
	fmt.Fprintf(conn, "%s\r\n", cmd)

	// Read response until prompt
	for {
		line, err := reader.ReadString('\n')
		builder.WriteString(line)
		if strings.Contains(line, "accel-ppp>") || err != nil {
			break
		}
	}
	return builder.String(), nil
}

func (a *AccelCLI) DisconnectUser(username string) error {
	_, err := a.send("terminate username " + username)
	return err
}

func (a *AccelCLI) ReloadConfig() error {
	_, err := a.send("reload")
	return err
}

func (a *AccelCLI) GetOnlineCount() (int, error) {
	out, err := a.send("show stat")
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "pppoe:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				n, _ := strconv.Atoi(fields[1])
				return n, nil
			}
		}
	}
	return 0, nil
}

// ListSessions parses `show sessions` from accel-ppp CLI
// Format: username | ip | mac | state | uptime | rx_bytes | tx_bytes
func (a *AccelCLI) ListSessions() ([]*domain.Session, error) {
	out, err := a.send("show sessions")
	if err != nil {
		return nil, err
	}

	var sessions []*domain.Session
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "accel") || strings.HasPrefix(line, "username") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 5 {
			continue
		}
		s := &domain.Session{
			Username:   parts[0],
			FramedIP:   parts[1],
			MacAddress: parts[2],
			StartedAt:  time.Now(),
			LastUpdate: time.Now(),
		}
		if len(parts) >= 7 {
			s.RxBytes, _ = strconv.ParseInt(parts[5], 10, 64)
			s.TxBytes, _ = strconv.ParseInt(parts[6], 10, 64)
		}
		sessions = append(sessions, s)
	}
	return sessions, nil
}

func (a *AccelCLI) GetSessionByUsername(username string) (*domain.Session, error) {
	sessions, err := a.ListSessions()
	if err != nil {
		return nil, err
	}
	for _, s := range sessions {
		if s.Username == username {
			return s, nil
		}
	}
	return nil, fmt.Errorf("session not found for %s", username)
}

// ─── TC Shaper → HTB + fq_codel ──────────────────────────────────────────────

type TcImpl struct{}

func NewTcShaper() domain.TcShaper {
	return &TcImpl{}
}

// ApplyShape sets HTB rate limits on a per-session classid basis via "tc" command.
// In production call exec.Command("tc", ...) here; for now, logs the intent.
func (t *TcImpl) ApplyShape(iface, sessionID string, rxKbps, txKbps int64) error {
	// Production: run tc qdisc + class + filter per session
	// exec.Command("tc", "class", "change", "dev", iface, "parent", "1:1",
	//   "classid", classID, "htb", "rate", strconv.Itoa(int(rxKbps))+"kbit").Run()
	return nil
}

func (t *TcImpl) RemoveShape(iface, sessionID string) error {
	return nil
}

// ─── Redis Event Engine ───────────────────────────────────────────────────────

type RedisEventEngineImpl struct {
	cache *repository.RedisCache
}

func NewRedisEventEngine(cache *repository.RedisCache) domain.RedisEventEngine {
	return &RedisEventEngineImpl{cache: cache}
}

func (r *RedisEventEngineImpl) PublishEvent(channel string, payload interface{}) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return r.cache.Client.Publish(context.Background(), channel, data).Err()
}

// SubscribeSessionEvents continuously reads from Redis "session_events" channel
// and calls handler for each decoded event.
func (r *RedisEventEngineImpl) SubscribeSessionEvents(handler func(event *domain.SessionEvent)) error {
	ctx := context.Background()
	pubsub := r.cache.Client.Subscribe(ctx, "session_events", "user_events")

	go func() {
		ch := pubsub.Channel()
		for msg := range ch {
			var event domain.SessionEvent
			if err := json.Unmarshal([]byte(msg.Payload), &event); err == nil {
				handler(&event)
			}
		}
	}()
	return nil
}
