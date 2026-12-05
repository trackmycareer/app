package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
	// Embeds the IANA zone database so user time zones resolve even in a
	// container image without /usr/share/zoneinfo.
	_ "time/tzdata"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/trackmycareer/app/internal/admin"
	"github.com/trackmycareer/app/internal/application"
	"github.com/trackmycareer/app/internal/auth"
	"github.com/trackmycareer/app/internal/certification"
	"github.com/trackmycareer/app/internal/cloudflare"
	"github.com/trackmycareer/app/internal/company"
	"github.com/trackmycareer/app/internal/compensation"
	"github.com/trackmycareer/app/internal/config"
	"github.com/trackmycareer/app/internal/customdomain"
	"github.com/trackmycareer/app/internal/database"
	"github.com/trackmycareer/app/internal/emailtoken"
	"github.com/trackmycareer/app/internal/export"
	"github.com/trackmycareer/app/internal/gamification"
	"github.com/trackmycareer/app/internal/importer"
	"github.com/trackmycareer/app/internal/job"
	"github.com/trackmycareer/app/internal/jobtitle"
	"github.com/trackmycareer/app/internal/linkedaccount"
	"github.com/trackmycareer/app/internal/location"
	"github.com/trackmycareer/app/internal/logger"
	"github.com/trackmycareer/app/internal/mailer"
	"github.com/trackmycareer/app/internal/mfa"
	"github.com/trackmycareer/app/internal/mfa/backup"
	mfacrypto "github.com/trackmycareer/app/internal/mfa/crypto"
	"github.com/trackmycareer/app/internal/mfa/passkey"
	"github.com/trackmycareer/app/internal/mfa/totp"
	"github.com/trackmycareer/app/internal/middleware"
	"github.com/trackmycareer/app/internal/notification"
	"github.com/trackmycareer/app/internal/packet"
	"github.com/trackmycareer/app/internal/passwordreset"
	"github.com/trackmycareer/app/internal/polar"
	"github.com/trackmycareer/app/internal/profile"
	"github.com/trackmycareer/app/internal/review"
	"github.com/trackmycareer/app/internal/scheduler"
	"github.com/trackmycareer/app/internal/search"
	"github.com/trackmycareer/app/internal/settings"
	"github.com/trackmycareer/app/internal/skill"
	"github.com/trackmycareer/app/internal/storage"
	"github.com/trackmycareer/app/internal/tag"
	"github.com/trackmycareer/app/internal/user"
	"github.com/trackmycareer/app/internal/verification"
	"github.com/trackmycareer/app/internal/weeklyprompt"
	"github.com/trackmycareer/app/internal/win"
	"github.com/trackmycareer/app/internal/workingtime"
	"github.com/trackmycareer/app/pkg/response"

	gocache "github.com/patrickmn/go-cache"
	"golang.org/x/time/rate"

	_ "github.com/joho/godotenv/autoload"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("loading config: %v", err)
	}

	if len(cfg.JWTSecret) < 32 {
		if cfg.Env == "production" {
			log.Fatal("JWT_SECRET must be at least 32 characters; generate one with: openssl rand -base64 48")
		}
		slog.Warn("JWT_SECRET is shorter than 32 characters; this is insecure for production")
	}

	// MFA encryption key
	var mfaEncryptor *mfacrypto.Encryptor
	mfaKey, err := cfg.MFAKeyBytes()
	if err != nil {
		if cfg.Env == "production" {
			log.Fatalf("MFA_ENCRYPTION_KEY: %v", err)
		}
		slog.Warn("MFA features unavailable", "reason", err.Error())
	} else {
		mfaEncryptor, err = mfacrypto.NewEncryptor(mfaKey)
		if err != nil {
			log.Fatalf("initialising MFA encryptor: %v", err)
		}
	}

	// Compensation encryption key (separate from the MFA key)
	var compensationEncryptor *mfacrypto.Encryptor
	compKey, err := cfg.CompensationKeyBytes()
	if err != nil {
		if cfg.Env == "production" {
			log.Fatalf("COMPENSATION_ENCRYPTION_KEY: %v", err)
		}
		slog.Warn("compensation history unavailable", "reason", err.Error())
	} else {
		compensationEncryptor, err = mfacrypto.NewEncryptor(compKey)
		if err != nil {
			log.Fatalf("initialising compensation encryptor: %v", err)
		}
	}

	logger.Init(cfg.Env)

	storageClient, err := storage.New(
		cfg.S3Endpoint, cfg.S3AccessKeyID, cfg.S3SecretAccessKey,
		cfg.S3Bucket, cfg.S3PublicURL, cfg.S3Region, cfg.S3UseSSL,
	)
	if err != nil {
		log.Fatalf("initialising S3 storage: %v", err)
	}

	if err := database.RunMigrations(cfg.DatabaseURL); err != nil {
		log.Fatalf("running migrations: %v", err)
	}

	ctx := context.Background()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connecting to database: %v", err)
	}
	defer pool.Close()

	// Seed admin user
	database.SeedAdmin(ctx, pool, cfg.AdminEmail, cfg.AdminPassword)

	// Repositories
	userRepo := user.NewRepository(pool)
	settingsRepo := settings.NewRepository(pool)
	tagRepo := tag.NewRepository(pool)
	winRepo := win.NewRepository(pool)
	jobRepo := job.NewRepository(pool)
	applicationRepo := application.NewRepository(pool)
	companyRepo := company.NewRepository(pool)
	jobtitleRepo := jobtitle.NewRepository(pool)
	locationRepo := location.NewRepository(pool)
	certRepo := certification.NewRepository(pool)
	skillRepo := skill.NewRepository(pool)
	gamificationRepo := gamification.NewRepository(pool)
	linkedAccountRepo := linkedaccount.NewRepository(pool)
	customDomainRepo := customdomain.NewRepository(pool)
	verificationRepo := verification.NewRepository(pool)
	notificationRepo := notification.NewRepository(pool)
	compensationRepo := compensation.NewRepository(pool)
	packetRepo := packet.NewRepository(pool)
	emailTokenRepo := emailtoken.NewRepository(pool)
	reviewRepo := review.NewRepository(pool)
	weeklyPromptRepo := weeklyprompt.NewRepository(pool)
	searchRepo := search.NewRepository(pool)

	// Services
	exportService := export.NewService(pool, compensationEncryptor)
	gamificationService := gamification.NewService(gamificationRepo)
	adminService := admin.NewService(pool, gamificationService)
	jwtManager := auth.NewJWTManager(cfg.JWTSecret)
	oauthManager := auth.NewOAuthManager(
		userRepo, settingsRepo, jwtManager,
		cfg.OAuthGoogleClientID, cfg.OAuthGoogleClientSecret,
		cfg.OAuthGitHubClientID, cfg.OAuthGitHubClientSecret,
		cfg.FrontendURL,
	)
	authService := auth.NewService(userRepo, jwtManager)
	mailService := mailer.New(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom, cfg.FrontendURL)
	verificationService := verification.NewService(verificationRepo, userRepo, mailService)
	notificationService := notification.NewService(notificationRepo, mailService)
	reviewService := review.NewService(reviewRepo, notificationRepo, mailService, cfg.EmailEnabled(), cfg.FrontendURL)
	weeklyPromptService := weeklyprompt.NewService(weeklyPromptRepo, userRepo, emailTokenRepo, reviewService,
		mailService, cfg.EmailEnabled(), cfg.FrontendURL, cfg.APIBaseURL())
	passwordResetRepo := passwordreset.NewRepository(pool)

	// MFA services
	totpRepo := totp.NewRepository(pool)
	passkeyRepo := passkey.NewRepository(pool)
	backupRepo := backup.NewRepository(pool)

	var mfaService *mfa.Service
	var mfaHandler *mfa.Handler
	if mfaEncryptor != nil {
		frontendParsed, parseErr := url.Parse(cfg.FrontendURL)
		if parseErr != nil {
			log.Fatalf("parsing FRONTEND_URL: %v", parseErr)
		}
		rpID := frontendParsed.Hostname()

		totpService := totp.NewService(totpRepo, mfaEncryptor, "trackmy.career")
		passkeyService, passkeyErr := passkey.NewService(passkeyRepo, rpID, "trackmy.career", cfg.FrontendURL)
		if passkeyErr != nil {
			log.Fatalf("initialising passkey service: %v", passkeyErr)
		}
		backupService := backup.NewService(backupRepo, mfaKey)

		mfaService = mfa.NewService(totpService, passkeyService, backupService, userRepo)
		mfaHandler = mfa.NewHandler(mfaService, userRepo)
	}

	// Compensation is encrypted at rest with its own AES key, so it is only
	// available when that key is configured (always true in production).
	var compensationHandler *compensation.Handler
	if compensationEncryptor != nil {
		compensationService := compensation.NewService(compensationRepo, compensationEncryptor)
		compensationHandler = compensation.NewHandler(compensationService, gamificationService)
	}

	// Password reset service (after MFA so we can wire MFA verification)
	var mfaCodeVerifier passwordreset.MFACodeVerifier
	var passkeyChallengeFunc passwordreset.PasskeyChallengeFunc
	if mfaService != nil {
		mfaCodeVerifier = func(ctx context.Context, userID uuid.UUID, method, code string) error {
			return mfaService.VerifyAnyMethod(ctx, userID, mfa.Method(method), code)
		}
		passkeyChallengeFunc = func(ctx context.Context, userID uuid.UUID) (any, error) {
			passkeys, err := mfaService.Passkey().ListByUserID(ctx, userID)
			if err != nil {
				return nil, err
			}
			return mfaService.Passkey().BeginAuthentication(ctx, userID, passkeys)
		}
	}
	passwordResetService := passwordreset.NewService(passwordResetRepo, userRepo, mailService, cfg.FrontendURL, mfaCodeVerifier)

	winService := win.NewService(winRepo)
	jobService := job.NewService(jobRepo)
	applicationService := application.NewService(applicationRepo)
	certService := certification.NewService(certRepo)
	skillService := skill.NewService(skillRepo)
	packetService := packet.NewService(packetRepo, cfg.FrontendURL)
	searchService := search.NewService(searchRepo)
	companyCache := gocache.New(5*time.Minute, 10*time.Minute)
	companyClient := company.NewCompaniesHouseClient(cfg.CompaniesHouseAPIKey, cfg.CompaniesHouseBaseURL)
	companyService := company.NewService(companyRepo, companyCache, companyClient)
	jobtitleService := jobtitle.NewService(jobtitleRepo)
	locationCache := gocache.New(5*time.Minute, 10*time.Minute)
	photonClient := location.NewPhotonClient(cfg.PhotonBaseURL)
	locationService := location.NewService(locationRepo, locationCache, photonClient)
	linkedAccountService := linkedaccount.NewService(linkedAccountRepo)

	// Cloudflare for SaaS (custom domains)
	var cfClient *cloudflare.Client
	if cfg.CloudflareEnabled() {
		cfClient = cloudflare.NewClient(cfg.CloudflareAPIToken, cfg.CloudflareZoneID, cfg.CloudflareCustomFallback)
	}
	customDomainService := customdomain.NewService(customDomainRepo, cfClient, cfg.CloudflareCustomFallback)

	// Import
	importerService := importer.NewService(jobRepo, certRepo, skillRepo, winRepo, userRepo, gamificationService)

	// Handlers
	importerHandler := importer.NewHandler(importerService)
	adminHandler := admin.NewHandler(adminService, userRepo)
	authHandler := auth.NewHandler(authService, oauthManager, settingsRepo, cfg.FrontendURL, verificationService, mfaService)
	exportHandler := export.NewHandler(exportService)
	userHandler := user.NewHandler(userRepo, storageClient, customDomainService) // customDomainService implements user.DomainCleaner
	settingsHandler := settings.NewHandler(settingsRepo)
	// Working time is plain configuration, not encrypted, so unlike compensation
	// it does not depend on the compensation key being set.
	workingTimeHandler := workingtime.NewHandler(workingtime.NewService(workingtime.NewRepository(pool)))
	tagHandler := tag.NewHandler(tagRepo)
	winHandler := win.NewHandler(winService, gamificationService)
	jobHandler := job.NewHandler(jobService, gamificationService)
	applicationHandler := application.NewHandler(applicationService, gamificationService)
	certHandler := certification.NewHandler(certService, gamificationService)
	skillHandler := skill.NewHandler(skillService, gamificationService)
	notificationHandler := notification.NewHandler(notificationService)
	companyHandler := company.NewHandler(companyService)
	jobtitleHandler := jobtitle.NewHandler(jobtitleService)
	locationHandler := location.NewHandler(locationService)
	gamificationHandler := gamification.NewHandler(gamificationService)
	packetHandler := packet.NewHandler(packetService, jwtManager, cfg.AllowedOrigins, cfg.FrontendURL)
	linkedAccountHandler := linkedaccount.NewHandler(
		linkedAccountService, cfg.FrontendURL,
		cfg.OAuthLinkedInClientID, cfg.OAuthLinkedInClientSecret,
		cfg.OAuthGitHubClientID, cfg.OAuthGitHubClientSecret,
		cfg.JWTSecret,
	)
	verificationHandler := verification.NewHandler(verificationService)
	passwordResetHandler := passwordreset.NewHandler(passwordResetService, passkeyChallengeFunc)
	customDomainHandler := customdomain.NewHandler(customDomainService, userRepo)
	reviewHandler := review.NewHandler(reviewService)
	weeklyPromptHandler := weeklyprompt.NewHandler(weeklyPromptService)
	weeklyPromptPublic := weeklyprompt.NewPublicHandler(weeklyPromptService)
	searchHandler := search.NewHandler(searchService)
	profileHandler := profile.NewHandler(userRepo, gamificationRepo, winRepo, jobRepo, certRepo, skillRepo, linkedAccountService, customDomainRepo)

	// Router
	router := gin.New()

	// Configure trusted proxies for accurate client IP detection.
	// When TRUSTED_PROXIES is empty (default), trust no proxies so
	// c.ClientIP() returns the direct connection address.
	trustedProxies := cfg.TrustedProxyList()
	if err := router.SetTrustedProxies(trustedProxies); err != nil {
		slog.Warn("failed to set trusted proxies", "error", err)
	}

	router.MaxMultipartMemory = 10 << 20 // 10 MB for multipart uploads
	router.Use(middleware.RequestLogger())
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		if c.ContentType() == "application/json" {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20) // 1 MB
		}
		c.Next()
	})
	router.Use(middleware.CORS(cfg.AllowedOrigins, func(hostname string) bool {
		d, err := customDomainRepo.GetByDomain(context.Background(), hostname)
		return err == nil && d != nil && d.Status == "active"
	}))
	router.Use(middleware.SecurityHeaders())

	// Health check
	router.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"status": "healthy"})
	})

	// API v1
	v1 := router.Group("/api/v1")

	// Auth routes (public, with per-route IP rate limiting)
	authGroup := v1.Group("/auth")
	{
		// Login: 5 req/min per IP, burst 10
		authGroup.POST("/login", middleware.IPRateLimit(rate.Limit(5.0/60.0), 10), authHandler.Login)
		// Register: 3 req/min per IP, burst 5
		authGroup.POST("/register", middleware.IPRateLimit(rate.Limit(3.0/60.0), 5), authHandler.Register)
		// Refresh: 10 req/min per IP, burst 20
		authGroup.POST("/refresh", middleware.IPRateLimit(rate.Limit(10.0/60.0), 20), authHandler.Refresh)

		authGroup.GET("/providers", authHandler.Providers)
		authGroup.POST("/verify-email/confirm", verificationHandler.VerifyEmail)
		// Password reset: 3 req/min per IP, burst 5
		authGroup.POST("/forgot-password", middleware.IPRateLimit(rate.Limit(3.0/60.0), 5), passwordResetHandler.ForgotPassword)
		// Reset password: 5 req/min per IP, burst 10
		authGroup.POST("/reset-password", middleware.IPRateLimit(rate.Limit(5.0/60.0), 10), passwordResetHandler.ResetPassword)
		// Reset password passkey challenge: 5 req/min per IP, burst 10
		authGroup.POST("/reset-password/passkey-challenge", middleware.IPRateLimit(rate.Limit(5.0/60.0), 10), passwordResetHandler.PasskeyChallenge)
		// MFA verification during login: 5 req/min per IP, burst 10
		authGroup.POST("/mfa/verify", middleware.IPRateLimit(rate.Limit(5.0/60.0), 10), authHandler.VerifyMFA)
		// MFA passkey challenge during login: 5 req/min per IP, burst 10
		authGroup.POST("/mfa/passkey/challenge", middleware.IPRateLimit(rate.Limit(5.0/60.0), 10), authHandler.MFAPasskeyChallenge)
		authGroup.GET("/:provider", authHandler.OAuthInitiate)
		authGroup.POST("/:provider/callback", authHandler.OAuthCallback)
	}

	// Public email change confirmation (no auth, user clicks link from email)
	v1.POST("/user/me/email/confirm", verificationHandler.ConfirmEmailChange)

	// Public profile routes (no auth required)
	v1.GET("/profiles/:username", profileHandler.GetPublicProfile)
	v1.GET("/profiles/by-domain/:domain", middleware.IPRateLimit(rate.Limit(30.0/60.0), 60), profileHandler.GetPublicProfileByDomain)

	// Shared review packets (public, no auth). Headers run before the limiter
	// so 429s also carry them; one limiter instance covers both routes.
	sharedGroup := v1.Group("/shared")
	sharedGroup.Use(packet.ViewerHeaders(), middleware.IPRateLimit(rate.Limit(30.0/60.0), 30))
	{
		sharedGroup.GET("/:token", packetHandler.View)
		sharedGroup.POST("/:token/opened", packetHandler.Opened)
	}

	// Weekly prompt email links (public, the token is the only credential).
	// Same header-then-limiter order as /shared; one limiter covers all four.
	emailActions := v1.Group("/email-actions")
	emailActions.Use(weeklyprompt.PublicHeaders(), middleware.IPRateLimit(rate.Limit(30.0/60.0), 30))
	{
		emailActions.GET("/:token", weeklyPromptPublic.Status)
		emailActions.POST("/:token", weeklyPromptPublic.Act)
		emailActions.GET("/:token/unsubscribe", weeklyPromptPublic.RedirectToPage)
		emailActions.POST("/:token/unsubscribe", weeklyPromptPublic.OneClick)
	}

	// Public config (feature flags)
	v1.GET("/config", polar.GetConfigHandler(cfg))

	// Linked account OAuth callbacks (public, browser redirects from providers)
	v1.POST("/linked-accounts/link/:provider/callback", linkedAccountHandler.HandleCallback)

	// Protected routes (authenticated, but no email verification required)
	protected := v1.Group("")
	protected.Use(middleware.AuthRequired(jwtManager))
	{
		// These routes must work for unverified users
		protected.GET("/user/me", userHandler.GetMe)
		protected.POST("/user/me/accept-terms", userHandler.AcceptTerms)
		protected.POST("/auth/logout", authHandler.Logout)
		protected.POST("/auth/verify-email/send", verificationHandler.SendVerification)
	}

	// Protected routes requiring verified email
	verified := v1.Group("")
	verified.Use(middleware.AuthRequired(jwtManager))
	verified.Use(middleware.EmailVerifiedRequired())
	{
		// User
		verified.PUT("/user/me", userHandler.UpdateMe)
		verified.PUT("/user/me/password", userHandler.ChangePassword)
		verified.POST("/user/me/avatar", userHandler.UploadAvatar)
		verified.DELETE("/user/me/avatar", userHandler.DeleteAvatar)
		verified.POST("/user/me/delete", userHandler.DeleteAccount)
		verified.PUT("/user/me/newsletter", userHandler.UpdateNewsletter)
		verified.PUT("/user/me/timezone", userHandler.UpdateTimezone)

		// Email change
		verified.POST("/user/me/email/change", verificationHandler.RequestEmailChange)

		// Profile settings
		verified.GET("/user/me/profile", profileHandler.GetProfileSettings)
		verified.PUT("/user/me/profile", profileHandler.UpdateProfileSettings)

		// Working time used to annualise day, hour and week pay rates
		verified.GET("/user/me/working-time", workingTimeHandler.Get)
		verified.PUT("/user/me/working-time", workingTimeHandler.Update)

		// Tags
		verified.GET("/tags", tagHandler.List)
		verified.POST("/tags", tagHandler.Create)
		verified.PUT("/tags/:id", tagHandler.Update)
		verified.DELETE("/tags/:id", tagHandler.Delete)

		// Wins
		verified.GET("/wins", winHandler.List)
		verified.POST("/wins", winHandler.Create)
		// /wins/role-backfill is registered before /wins/:id.
		verified.GET("/wins/role-backfill", winHandler.RoleBackfillPreview)
		verified.POST("/wins/role-backfill", winHandler.RoleBackfill)
		verified.GET("/wins/:id", winHandler.Get)
		verified.PUT("/wins/:id", winHandler.Update)
		verified.DELETE("/wins/:id", winHandler.Delete)

		// Jobs
		verified.GET("/jobs", jobHandler.List)
		verified.POST("/jobs", jobHandler.Create)
		verified.GET("/jobs/:id", jobHandler.Get)
		verified.PUT("/jobs/:id", jobHandler.Update)
		verified.DELETE("/jobs/:id", jobHandler.Delete)
		verified.POST("/jobs/:id/review-discovery/dismiss", jobHandler.DismissReviewDiscovery)

		// Weekly prompt and review cycles
		verified.GET("/weekly-prompt", weeklyPromptHandler.Get)
		verified.PUT("/weekly-prompt", weeklyPromptHandler.Update)
		verified.POST("/weekly-prompt/resume", weeklyPromptHandler.Resume)
		verified.GET("/weekly-prompt/summary", weeklyPromptHandler.Summary)
		verified.POST("/weekly-prompt/card/dismiss", weeklyPromptHandler.DismissCard)
		verified.POST("/weekly-prompt/offer/dismiss", weeklyPromptHandler.DismissOffer)
		verified.GET("/reviews/upcoming", reviewHandler.Upcoming)
		verified.GET("/applications", applicationHandler.List)
		verified.POST("/applications", applicationHandler.Create)
		verified.GET("/applications/:id", applicationHandler.Get)
		verified.PUT("/applications/:id", applicationHandler.Update)
		verified.PATCH("/applications/:id/move", applicationHandler.Move)
		verified.DELETE("/applications/:id", applicationHandler.Delete)

		// Compensation (private, encrypted at rest; gated on the encryption key)
		if compensationHandler != nil {
			verified.GET("/compensation", compensationHandler.List)
			verified.POST("/compensation", compensationHandler.Create)
			verified.GET("/compensation/:id", compensationHandler.Get)
			verified.PUT("/compensation/:id", compensationHandler.Update)
			verified.DELETE("/compensation/:id", compensationHandler.Delete)
		}

		// Autocomplete search endpoints (rate-limited: 10 req/s per user, burst 20)
		searchGroup := verified.Group("")
		searchGroup.Use(middleware.SearchRateLimit(10, 20))
		{
			searchGroup.GET("/companies/search", companyHandler.Search)
			searchGroup.GET("/jobtitles/search", jobtitleHandler.Search)
			searchGroup.GET("/locations/search", locationHandler.Search)
			searchGroup.GET("/certifications/search", certHandler.Search)
			searchGroup.GET("/skills/search", skillHandler.Search)
		}

		// Global search. Its own limiter: 5 requests a second per user, burst
		// 15. The palette debounces at 200 ms, so typing peaks at 5 a second.
		// search.Recover keeps search terms out of gin's panic log.
		globalSearch := verified.Group("/search")
		globalSearch.Use(search.Recover(), middleware.SearchRateLimit(5, 15))
		{
			globalSearch.GET("", searchHandler.Palette)
			globalSearch.GET("/results", searchHandler.Results)
		}

		// Certifications
		verified.GET("/certifications", certHandler.List)
		verified.POST("/certifications", certHandler.Create)
		verified.GET("/certifications/:id", certHandler.Get)
		verified.PUT("/certifications/:id", certHandler.Update)
		verified.PATCH("/certifications/:id/status", certHandler.UpdateStatus)
		verified.DELETE("/certifications/:id", certHandler.Delete)

		// Skills
		verified.GET("/skills", skillHandler.List)
		verified.POST("/skills", skillHandler.Create)
		verified.GET("/skills/:id", skillHandler.Get)
		verified.PUT("/skills/:id", skillHandler.Update)
		verified.DELETE("/skills/:id", skillHandler.Delete)
		verified.POST("/skills/:id/evidence", skillHandler.AddEvidence)
		verified.DELETE("/skills/:id/evidence/:evidenceId", skillHandler.RemoveEvidence)

		// Review packets and share links. /packets/source is registered
		// before /packets/:id.
		verified.GET("/packets", packetHandler.List)
		verified.GET("/packets/source", packetHandler.Source)
		verified.POST("/packets", packetHandler.Create)
		verified.GET("/packets/:id", packetHandler.Get)
		verified.PUT("/packets/:id", packetHandler.Update)
		verified.DELETE("/packets/:id", packetHandler.Delete)
		verified.GET("/packets/:id/links", packetHandler.ListLinks)
		verified.POST("/packets/:id/links", packetHandler.CreateLink)
		verified.PATCH("/packets/:id/links/:linkId", packetHandler.ExtendLink)
		verified.POST("/packets/:id/links/:linkId/revoke", packetHandler.RevokeLink)

		// Notifications (in-app reminder centre + preferences)
		verified.GET("/notifications", notificationHandler.List)
		verified.GET("/notifications/unread-count", notificationHandler.UnreadCount)
		verified.POST("/notifications/read-all", notificationHandler.MarkAllRead)
		verified.PATCH("/notifications/:id/read", notificationHandler.MarkRead)
		verified.GET("/notifications/preferences", notificationHandler.GetPreferences)
		verified.PUT("/notifications/preferences", notificationHandler.UpdatePreferences)

		// Export
		// Each export loads everything the user owns, so it is limited per user
		// to 2 a minute with a burst of 5. SearchRateLimit is a generic per user
		// limiter; each call gets its own buckets, separate from search.
		exportGroup := verified.Group("/export")
		exportGroup.Use(middleware.SearchRateLimit(rate.Limit(2.0/60.0), 5))
		{
			exportGroup.GET("/json", exportHandler.ExportJSON)
			exportGroup.GET("/markdown", exportHandler.ExportMarkdown)
		}

		// Import
		importGroup := verified.Group("/import")
		{
			importGroup.POST("/preview", importerHandler.Preview)
			importGroup.POST("/confirm", importerHandler.Confirm)
			importGroup.GET("/templates/:type", importerHandler.Template)
		}

		// Gamification
		gamificationGroup := verified.Group("/gamification")
		{
			gamificationGroup.GET("/progress", gamificationHandler.GetProgress)
			gamificationGroup.GET("/badges", gamificationHandler.ListBadges)
			gamificationGroup.GET("/heatmap", gamificationHandler.GetHeatmap)
			gamificationGroup.GET("/streak", gamificationHandler.GetStreak)
		}

		// Linked accounts
		linkedGroup := verified.Group("/linked-accounts")
		{
			linkedGroup.GET("", linkedAccountHandler.List)
			linkedGroup.GET("/link/:provider", linkedAccountHandler.InitiateLink)
			linkedGroup.POST("/website", linkedAccountHandler.AddWebsite)
			linkedGroup.POST("/website/verify", linkedAccountHandler.VerifyWebsite)
			linkedGroup.DELETE("/:provider", linkedAccountHandler.Unlink)
		}

		// Custom domains (rate-limited: create 3/min, verify 10/min)
		customDomainGroup := verified.Group("/custom-domain")
		{
			customDomainGroup.POST("", middleware.IPRateLimit(rate.Limit(3.0/60.0), 5), customDomainHandler.Create)
			customDomainGroup.GET("", customDomainHandler.Get)
			customDomainGroup.DELETE("", customDomainHandler.Delete)
			customDomainGroup.POST("/verify", middleware.IPRateLimit(rate.Limit(10.0/60.0), 20), customDomainHandler.Verify)
			customDomainGroup.PUT("/theme", customDomainHandler.UpdateTheme)
		}

		// MFA management
		if mfaHandler != nil {
			mfaGroup := verified.Group("/user/me/mfa")
			{
				mfaGroup.GET("/status", mfaHandler.GetMFAStatus)
				mfaGroup.POST("/totp/setup", mfaHandler.SetupTOTP)
				mfaGroup.POST("/totp/verify", mfaHandler.VerifyTOTP)
				mfaGroup.DELETE("/totp", mfaHandler.DeleteTOTP)
				mfaGroup.POST("/passkeys/register/begin", mfaHandler.BeginPasskeyRegistration)
				mfaGroup.POST("/passkeys/register/complete", mfaHandler.CompletePasskeyRegistration)
				mfaGroup.GET("/passkeys", mfaHandler.ListPasskeys)
				mfaGroup.PUT("/passkeys/:id", mfaHandler.RenamePasskey)
				mfaGroup.DELETE("/passkeys/:id", mfaHandler.DeletePasskey)
				mfaGroup.GET("/backup-codes/count", mfaHandler.GetBackupCodeCount)
				mfaGroup.POST("/backup-codes/regenerate", mfaHandler.RegenerateBackupCodes)
				mfaGroup.POST("/disable", mfaHandler.DisableMFA)
			}
		}
	}

	// Admin routes
	adminGroup := verified.Group("/admin")
	adminGroup.Use(middleware.AdminRequired())
	adminGroup.Use(middleware.MFARequiredForAdmin())
	{
		adminGroup.GET("/users", adminHandler.ListUsers)
		adminGroup.GET("/users/:id", adminHandler.GetUser)
		adminGroup.DELETE("/users/:id", adminHandler.DeleteUser)
		adminGroup.PATCH("/users/:id/admin", adminHandler.ToggleAdmin)
		adminGroup.GET("/stats", adminHandler.GetStats)
		adminGroup.GET("/settings", settingsHandler.GetSettings)
		adminGroup.PUT("/settings", settingsHandler.UpdateSettings)

		// Badge management
		adminGroup.GET("/badges", gamificationHandler.AdminListBadges)
		adminGroup.POST("/badges", gamificationHandler.AdminCreateBadge)
		adminGroup.PUT("/badges/:id", gamificationHandler.AdminUpdateBadge)
		adminGroup.DELETE("/badges/:id", gamificationHandler.AdminDeleteBadge)
		adminGroup.POST("/badges/recalculate", gamificationHandler.AdminRecalculateBadges)
	}

	// Polar supporter integration (only when configured)
	if cfg.PolarEnabled() {
		polarClient := polar.NewClient(cfg.PolarAccessToken, cfg.PolarSandbox)
		polarHandler := polar.NewHandler(polarClient, cfg)
		polarWebhookHandler := polar.NewWebhookHandler(cfg.PolarWebhookSecret, userRepo, gamificationRepo)

		// Webhook endpoint (public, verified by signature)
		v1.POST("/webhooks/polar", polarWebhookHandler.HandleWebhook)

		// Checkout + portal endpoints (authenticated)
		verified.GET("/support/checkout", polarHandler.CreateCheckout)
		verified.GET("/support/portal", polarHandler.GetPortalURL)
	}

	// Start DNS re-verification background task.
	linkedaccount.StartReverification(ctx, linkedAccountRepo)

	// Background jobs. Every send is gated by a database claim or dedup key,
	// so overlapping runs or a second instance cannot double send.
	scheduler.Daily(ctx, "cert-reminders", 8, notificationService.RunDailyReminders)
	scheduler.Daily(ctx, "review-reminders", 8, reviewService.RunDaily)
	scheduler.Daily(ctx, "email-token-prune", 3, func(ctx context.Context) {
		n, err := emailTokenRepo.PruneExpired(ctx)
		if err != nil {
			slog.Error("pruning expired email tokens failed", "error", err)
			return
		}
		slog.Info("pruned expired email tokens", "count", n)
	})
	scheduler.Every(ctx, "weekly-prompt", 15*time.Minute, weeklyPromptService.RunSweep)

	// One-off backfill of streak history, in its own goroutine.
	gamificationService.StartStreakBackfill(ctx)

	// Graceful shutdown
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: router,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("server forced to shutdown: %v", err)
	}

	log.Println("server exited")
}
