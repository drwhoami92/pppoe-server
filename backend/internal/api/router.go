package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"isp-billing/internal/domain"
	"isp-billing/internal/service"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

type APIHandler struct {
	billing *service.BillingService
}

func SetupRouter(billing *service.BillingService) *chi.Mux {
	r := chi.NewRouter()

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(middleware.RequestID)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
	}))

	h := &APIHandler{billing: billing}

	r.Route("/api/v1", func(r chi.Router) {
		// Public
		r.Post("/auth/login", h.Login)

		// Health
		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			jsonOK(w, map[string]string{"status": "ok"})
		})

		// Protected group
		r.Group(func(r chi.Router) {
			r.Use(AuthMiddleware)

			// WebSocket for realtime dashboard
			r.Get("/stream", WebSocketStreamHandler(billing))

			// System stats (All roles)
			r.Get("/stats", h.GetStats)
			r.Get("/stats/history", h.GetHistory)

			// Users (NOC views, Admin edits)
			r.Route("/users", func(r chi.Router) {
				r.With(RequireRole("noc")).Get("/", h.ListUsers)
				r.With(RequireRole("admin")).Post("/", h.CreateUser)
				r.Route("/{username}", func(r chi.Router) {
					r.With(RequireRole("noc")).Get("/", h.GetUser)
					r.With(RequireRole("admin")).Put("/", h.UpdateUser)
					r.With(RequireRole("admin")).Delete("/", h.DeleteUser)
					r.With(RequireRole("admin")).Post("/suspend", h.SuspendUser)
					r.With(RequireRole("admin")).Post("/unsuspend", h.UnsuspendUser)
					r.With(RequireRole("noc")).Post("/disconnect", h.DisconnectSession)
					r.With(RequireRole("noc")).Get("/logs", h.GetUserLogs)
				})
			})

			// Sessions (NOC)
			r.Route("/sessions", func(r chi.Router) {
				r.Use(RequireRole("noc"))
				r.Get("/", h.ListSessions)
				r.Delete("/{username}", h.KickSession)
			})

			// Profiles (NOC views, Admin edits)
			r.Route("/profiles", func(r chi.Router) {
				r.With(RequireRole("noc")).Get("/", h.ListProfiles)
				r.With(RequireRole("admin")).Post("/", h.CreateProfile)
				r.With(RequireRole("admin")).Put("/{id}", h.UpdateProfile)
				r.With(RequireRole("admin")).Delete("/{id}", h.DeleteProfile)
			})

			// IP Pools (NOC)
			r.With(RequireRole("noc")).Get("/pools", h.ListIPPools)

			// Invoices (Finance)
			r.Route("/invoices", func(r chi.Router) {
				r.Use(RequireRole("finance"))
				r.Get("/", h.ListInvoices)
				r.Post("/{id}/pay", h.MarkInvoicePaid)
				r.Get("/export", h.ExportInvoicesCSV)
			})

			// Logs (Finance)
			r.Route("/logs", func(r chi.Router) {
				r.Use(RequireRole("finance"))
				r.Get("/", h.GetLogs)
				r.Get("/export", h.ExportLogsCSV)
			})
		})
	})

	// Prometheus
	r.Handle("/metrics", MetricsHandler())

	return r
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func jsonOK(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func paginationParams(r *http.Request) (page, pageSize int) {
	page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ = strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	return
}

// ─── Stats ────────────────────────────────────────────────────────────────────

func (h *APIHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.billing.GetSystemStats())
}

// ─── Users ────────────────────────────────────────────────────────────────────

func (h *APIHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	page, pageSize := paginationParams(r)
	search := r.URL.Query().Get("search")
	status := r.URL.Query().Get("status")
	result, err := h.billing.ListUsers(page, pageSize, search, status)
	if err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, result)
}

func (h *APIHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	user, err := h.billing.GetUser(username)
	if err != nil {
		jsonErr(w, "user not found", http.StatusNotFound)
		return
	}
	jsonOK(w, user)
}

func (h *APIHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Username == "" || req.Password == "" {
		jsonErr(w, "username and password are required", http.StatusBadRequest)
		return
	}
	user, err := h.billing.CreateUser(req)
	if err != nil {
		log.Printf("CreateUser error: %v", err)
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, user)
}

func (h *APIHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	var req domain.UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if err := h.billing.UpdateUser(username, req); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"message": "updated"})
}

func (h *APIHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	if err := h.billing.DeleteUser(username); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) SuspendUser(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	if err := h.billing.SuspendUser(username); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"message": "suspended"})
}

func (h *APIHandler) UnsuspendUser(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	if err := h.billing.UnsuspendUser(username); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"message": "active"})
}

func (h *APIHandler) DisconnectSession(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	if err := h.billing.DisconnectSession(username); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"message": "disconnected"})
}

func (h *APIHandler) GetUserLogs(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	logs, err := h.billing.GetConnectionLogs(username, 100)
	if err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, logs)
}

// ─── Sessions ─────────────────────────────────────────────────────────────────

func (h *APIHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	page, pageSize := paginationParams(r)
	result, err := h.billing.ListActiveSessions(page, pageSize)
	if err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, result)
}

func (h *APIHandler) KickSession(w http.ResponseWriter, r *http.Request) {
	username := chi.URLParam(r, "username")
	if err := h.billing.DisconnectSession(username); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"message": "kicked"})
}

// ─── Profiles ─────────────────────────────────────────────────────────────────

func (h *APIHandler) ListProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.billing.ListProfiles()
	if err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, profiles)
}

func (h *APIHandler) CreateProfile(w http.ResponseWriter, r *http.Request) {
	var p domain.Profile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		jsonErr(w, "invalid request", http.StatusBadRequest)
		return
	}
	if err := h.billing.CreateProfile(&p); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, p)
}

func (h *APIHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var p domain.Profile
	json.NewDecoder(r.Body).Decode(&p)
	p.ID = id
	if err := h.billing.UpdateProfile(&p); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, p)
}

func (h *APIHandler) DeleteProfile(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.billing.DeleteProfile(id); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ─── IP Pools ─────────────────────────────────────────────────────────────────

func (h *APIHandler) ListIPPools(w http.ResponseWriter, r *http.Request) {
	pools, err := h.billing.ListIPPools()
	if err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, pools)
}

// ─── Logs ─────────────────────────────────────────────────────────────────────

func (h *APIHandler) GetLogs(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 500 {
		limit = 100
	}
	logs, err := h.billing.GetConnectionLogs(username, limit)
	if err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, logs)
}

// ─── Invoicing ────────────────────────────────────────────────────────────────

func (h *APIHandler) ListInvoices(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	status := r.URL.Query().Get("status")
	invs, err := h.billing.ListInvoices(username, status)
	if err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, invs)
}

func (h *APIHandler) MarkInvoicePaid(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.billing.MarkInvoicePaid(id); err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonOK(w, map[string]string{"message": "paid"})
}

// ─── Authentication ───────────────────────────────────────────────────────────

func (h *APIHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, "invalid request", http.StatusBadRequest)
		return
	}

	admin, err := h.billing.AuthenticateAdmin(req.Username, req.Password)
	if err != nil {
		jsonErr(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	token, err := GenerateJWT(admin.Username, admin.Role)
	if err != nil {
		jsonErr(w, "failed to generate token", http.StatusInternalServerError)
		return
	}

	jsonOK(w, map[string]string{
		"token":    token,
		"username": admin.Username,
		"role":     admin.Role,
		"name":     admin.Name,
	})
}

// ─── Reporting & Exports ──────────────────────────────────────────────────────

func (h *APIHandler) ExportInvoicesCSV(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	status := r.URL.Query().Get("status")
	invs, err := h.billing.ListInvoices(username, status)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="invoices_report.csv"`)
	wr := csv.NewWriter(w)
	defer wr.Flush()

	_ = wr.Write([]string{"ID", "Username", "Amount", "Period Start", "Period End", "Status", "Paid At", "Created At"})
	for _, inv := range invs {
		paidAt := "—"
		if inv.PaidAt != nil {
			paidAt = inv.PaidAt.Format(time.RFC3339)
		}
		_ = wr.Write([]string{
			inv.ID, inv.Username, fmt.Sprintf("%.2f", inv.Amount),
			inv.PeriodStart.Format("2006-01-02"), inv.PeriodEnd.Format("2006-01-02"),
			inv.Status, paidAt, inv.CreatedAt.Format(time.RFC3339),
		})
	}
}

func (h *APIHandler) ExportLogsCSV(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	logs, err := h.billing.GetConnectionLogs(username, 1000)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="connection_logs.csv"`)
	wr := csv.NewWriter(w)
	defer wr.Flush()

	_ = wr.Write([]string{"ID", "Time", "Event", "Username", "IP", "Reason"})
	for _, l := range logs {
		_ = wr.Write([]string{
			l.ID, l.EventTime.Format(time.RFC3339), l.EventType, l.Username, l.FramedIP, l.Reason,
		})
	}
}

func (h *APIHandler) GetHistory(w http.ResponseWriter, r *http.Request) {
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	if hours <= 0 {
		hours = 24
	}

	stats, err := h.billing.GetHistoricalStats(hours)
	if err != nil {
		jsonErr(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// For simulation, if stats is empty, generate some points.
	if len(stats) == 0 {
		for i := 0; i < 24; i++ {
			stats = append(stats, &domain.SystemStats{
				OnlineSessions: 400 + i*10,
				TotalRxGbps:    2.5 + float64(i)*0.01,
				TotalTxGbps:    0.5 + float64(i)*0.01,
				UpdatedAt:      time.Now().Add(time.Duration(-i) * time.Hour),
			})
		}
	}

	jsonOK(w, stats)
}
