package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strings"
	"time"

	mysql "github.com/go-sql-driver/mysql"

	"kampustix/internal/config"
	"kampustix/internal/handler"
	"kampustix/internal/middleware"
	"kampustix/internal/repository"
	"kampustix/internal/service"
)

func main() {
	// 1. TAHAP KONFIGURASI: Membaca file .env
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	// 2. TAHAP DATABASE: Buka koneksi ke MySQL
	db, err := bukaDB(cfg.DBDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// 3. TAHAP VIEW: Inisialisasi template renderer HTML
	view := handler.NewRenderer()

	// 4. PERAKITAN DEPENDENCY (Anggota 1: User & Auth)
	userRepo := &repository.UserRepo{DB: db}
	authSvc := &service.AuthService{UserRepo: userRepo}
	authMw := middleware.NewAuthMiddleware(userRepo)
	authHandler := &handler.AuthHandler{AuthSvc: authSvc, View: view}

	// 4a. PERAKITAN DEPENDENCY (Anggota 2: Master Event)
	eventRepo := &repository.EventRepo{DB: db}
	eventSvc := &service.EventService{Repo: eventRepo}
	eventHandler := &handler.EventHandler{
		EventSvc: eventSvc,
		View:     view,
	}

	// 4b. PERAKITAN DEPENDENCY (Anggota 5: Tiket Saya, Transfer & Refund)
	refundRepo := &repository.RefundRepo{DB: db}
	ticketSvc := &service.TicketService{RefundRepo: refundRepo}
	ticketHandler := &handler.TicketHandler{
		TicketSvc: ticketSvc,
		View:      view,
	}

	// 4b. PERAKITAN DEPENDENCY (Anggota 6: Gatekeeper)
	gatekeeperRepo := &repository.GatekeeperRepo{DB: db}
	gatekeeperSvc := &service.GatekeeperService{Repo: gatekeeperRepo}
	gatekeeperHandler := &handler.GatekeeperHandler{
		GatekeeperSvc: gatekeeperSvc,
		View:          view,
	}

	// 4c. PERAKITAN DEPENDENCY (Anggota 4: Promo & Laporan Keuangan)
	promoRepo := &repository.PromoReportRepo{DB: db}
	promoSvc := &service.PromoReportService{Repo: promoRepo}
	reportHandler := &handler.ReportHandler{Svc: promoSvc, View: view}

	// 4d. PERAKITAN DEPENDENCY (Anggota 3: Order & Checkout)
	orderRepo := repository.NewOrderRepository(db)
	orderSvc := service.NewOrderService(orderRepo)
	orderHandler := handler.NewOrderHandler(orderSvc, view)

	// 5. TAHAP PENDAFTARAN RUTE (ROUTING GO 1.22+)
	mux := http.NewServeMux()

	// --- A. Rute Publik / Katalog (Anggota 2) ---
	mux.HandleFunc("GET /{$}", eventHandler.Katalog)
	mux.HandleFunc("GET /events/{id}", eventHandler.Detail)

	// --- B. Rute Autentikasi (Anggota 1) ---
	// Rute /login & /register dibungkus 'RequireGuest':
	// Jika user sudah login, otomatis dilempar ke katalog (/)
	mux.Handle("GET /login", authMw.RequireGuest(http.HandlerFunc(authHandler.HalamanLoginRegister)))
	mux.Handle("POST /login", authMw.RequireGuest(http.HandlerFunc(authHandler.ProsesLogin)))
	mux.Handle("GET /register", authMw.RequireGuest(http.HandlerFunc(authHandler.HalamanLoginRegister)))
	mux.Handle("POST /register", authMw.RequireGuest(http.HandlerFunc(authHandler.ProsesRegister)))

	// Logout untuk user yang sedang login
	mux.HandleFunc("POST /logout", authHandler.ProsesLogout)

	// --- C. Rute Terproteksi Pembeli (Placeholder Anggota 3) ---

	// --- C2. Tiket Saya, Transfer, Refund & Batal Event (Anggota 5) ---
	mux.Handle("GET /my-tickets", authMw.RequireRole("BUYER")(http.HandlerFunc(ticketHandler.TiketSaya)))
	mux.Handle("POST /tickets/{id}/transfer", authMw.RequireRole("BUYER")(http.HandlerFunc(ticketHandler.TransferTiket)))
	mux.Handle("POST /tickets/{id}/refund", authMw.RequireRole("BUYER")(http.HandlerFunc(ticketHandler.RefundTiket)))
	mux.Handle("POST /admin/events/{id}/cancel", authMw.RequireRole("ADMIN")(http.HandlerFunc(ticketHandler.BatalkanEvent)))

	// --- D. Rute Terproteksi Admin (Anggota 2 & 4) ---

	// Master Event (Anggota 2)
	mux.Handle("GET /admin/events",
		authMw.RequireRole("ADMIN")(
			http.HandlerFunc(eventHandler.AdminEvent),
		),
	)

	mux.Handle("POST /admin/events",
		authMw.RequireRole("ADMIN")(
			http.HandlerFunc(eventHandler.TambahEvent),
		),
	)

	mux.Handle("POST /admin/events/{id}/update",
		authMw.RequireRole("ADMIN")(
			http.HandlerFunc(eventHandler.UpdateEvent),
		),
	)

	mux.Handle("POST /admin/events/{id}/delete",
		authMw.RequireRole("ADMIN")(
			http.HandlerFunc(eventHandler.HapusEvent),
		),
	)

	mux.Handle("POST /admin/events/{id}/categories",
		authMw.RequireRole("ADMIN")(
			http.HandlerFunc(eventHandler.TambahKategori),
		),
	)

	mux.Handle("POST /admin/categories/{id}/tiers",
		authMw.RequireRole("ADMIN")(
			http.HandlerFunc(eventHandler.TambahTier),
		),
	)

	mux.Handle(
		"POST /admin/tiers/{id}/update",
		authMw.RequireRole("ADMIN")(
			http.HandlerFunc(eventHandler.UpdateTier),
		),
	)

	// Anggota 4: Kode Promo & Laporan Keuangan (khusus ADMIN)
	mux.Handle("GET /admin/promos", authMw.RequireRole("ADMIN")(http.HandlerFunc(reportHandler.DaftarPromo)))
	mux.Handle("POST /admin/promos", authMw.RequireRole("ADMIN")(http.HandlerFunc(reportHandler.SimpanPromo)))
	mux.Handle("POST /admin/promos/{id}/toggle", authMw.RequireRole("ADMIN")(http.HandlerFunc(reportHandler.TogglePromo)))
	mux.Handle("GET /admin/reports/revenue", authMw.RequireRole("ADMIN")(http.HandlerFunc(reportHandler.LaporanRevenue)))

	// --- E. Rute Terproteksi Gatekeeper / Pintu Masuk (Anggota 6) ---
	mux.Handle("GET /gatekeeper/scan",
		authMw.RequireRole("GATEKEEPER", "ADMIN")(
			http.HandlerFunc(gatekeeperHandler.ScanPage),
		),
	)

	mux.Handle("POST /gatekeeper/validate",
		authMw.RequireRole("GATEKEEPER", "ADMIN")(
			http.HandlerFunc(gatekeeperHandler.ValidateTicket),
		),
	)

	mux.Handle("GET /tickets/{code}/print",
		authMw.RequireRole("BUYER")(
			http.HandlerFunc(gatekeeperHandler.PrintBuyerTicket),
		),
	)

	// --- F. Rute Terproteksi Buyer (Anggota 3: Order & Checkout) ---

	// Menampilkan halaman checkout
	mux.Handle("GET /checkout",
		authMw.RequireRole("BUYER")(
			http.HandlerFunc(orderHandler.ShowCheckoutForm),
		),
	)

	// Memproses checkout dan membuat pesanan
	mux.Handle("POST /checkout",
		authMw.RequireRole("BUYER")(
			http.HandlerFunc(orderHandler.HandleCheckout),
		),
	)

	// Menampilkan halaman pembayaran
	mux.Handle("GET /orders/{id}/payment",
		authMw.RequireRole("BUYER")(
			http.HandlerFunc(orderHandler.ShowPaymentPage),
		),
	)

	// Simulasi pembayaran berhasil
	mux.Handle("POST /orders/{id}/pay-simulate",
		authMw.RequireRole("BUYER")(
			http.HandlerFunc(orderHandler.HandlePaySimulate),
		),
	)

	// Pembatalan manual pesanan oleh BUYER sebelum hold 15 menit berakhir.
	mux.Handle("POST /orders/{id}/cancel",
		authMw.RequireRole("BUYER")(
			http.HandlerFunc(orderHandler.HandleCancelOrder),
		),
	)

	// 6. MIDDLEWARE GLOBAL CHAINING
	// Request Masuk -> Logging -> Authenticate (Periksa Cookie) -> Mux Router
	handlerDenganAuth := authMw.Authenticate(mux)
	handlerUtama := middleware.Logging(handlerDenganAuth)

	// 7. JALANKAN SERVER
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handlerUtama,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("server KampusTix jalan di %s", cfg.Addr)
	log.Fatal(srv.ListenAndServe())
}

func bukaDB(dsn string) (*sql.DB, error) {
	// Pastikan driver MySQL memakai timezone lokal (mis. WIB) jika DSN belum menentukan loc=
	// agar time.Time Go sinkron dengan NOW() pada MySQL/MariaDB.
	if parsed, err := mysql.ParseDSN(dsn); err == nil && !strings.Contains(strings.ToLower(dsn), "loc=") {
		parsed.Loc = time.Local
		dsn = parsed.FormatDSN()
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}

	// Konfigurasi connection pool agar aman saat lonjakan traffic dan bebas stale connection
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(2 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	log.Println("database MySQL terhubung")
	return db, nil
}
