package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/auditlog"
	"github.com/netgroup-polito/prognose/backend/internal/booking"
	"github.com/netgroup-polito/prognose/backend/internal/eventprocessor"
	"github.com/netgroup-polito/prognose/backend/internal/identity"
	"github.com/netgroup-polito/prognose/backend/internal/isoimage"
	"github.com/netgroup-polito/prognose/backend/internal/notification"
	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/config"
	"github.com/netgroup-polito/prognose/backend/internal/platform/keycloak"
	"github.com/netgroup-polito/prognose/backend/internal/platform/observability"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/resource"
	"github.com/netgroup-polito/prognose/backend/internal/resourcetype"
	"github.com/netgroup-polito/prognose/backend/internal/webhook"
	"github.com/netgroup-polito/prognose/backend/migrations"
)

const (
	shutdownGracePeriod = 20 * time.Second
	startupTimeout      = 30 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("the service stopped", slog.String("error.message", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	settings, err := config.Load()
	if err != nil {
		return err
	}

	logger := observability.NewLogger(settings.LogLevel)
	slog.SetDefault(logger)

	startupContext, cancelStartup := context.WithTimeout(context.Background(), startupTimeout)
	defer cancelStartup()

	connectionString, err := settings.DatabaseConnectionString()
	if err != nil {
		return err
	}

	databasePool, err := postgres.Connect(startupContext, connectionString)
	if err != nil {
		return err
	}
	defer databasePool.Close()

	// Before the check below, because on a fresh database there is nothing to check yet.
	// Safe to run against a database that already has the schema: it recognises that case and
	// records the first migration as applied rather than running it. See postgres.Migrate.
	if settings.RunMigrations {
		applied, err := postgres.Migrate(startupContext, databasePool, migrations.Files, logger)
		if err != nil {
			return err
		}
		if applied > 0 {
			logger.Info("the database schema was brought up to date",
				slog.Int("db.migration.applied", applied))
		}
	}

	if err := postgres.AssertExpectedSchema(startupContext, databasePool, logger); err != nil {
		return err
	}

	tokenVerifier := auth.NewKeycloakVerifier(context.Background(),
		settings.KeycloakAuthServerURL, settings.KeycloakRealm)

	directory := keycloak.NewDirectory(settings.KeycloakAuthServerURL, settings.KeycloakRealm,
		settings.KeycloakClientID, settings.KeycloakClientSecret, logger)

	resourceTypes := resourcetype.NewFeature(resourcetype.NewStore(databasePool),
		resourcetype.NewDatabaseTransactor(databasePool), directory, logger)
	resources := resource.NewFeature(resource.NewStore(databasePool),
		resource.NewDatabaseTransactor(databasePool, directory), directory, logger)
	bookings := booking.NewFeature(booking.NewStore(databasePool),
		booking.NewDatabaseTransactor(databasePool, directory), directory, logger)
	webhookSignatures := webhook.NewSignatures(databasePool)
	notifications := notification.NewFeature(notification.NewStore(databasePool),
		notification.NewDatabaseTransactor(databasePool), webhookSignatures, directory, logger)
	isoImages := isoimage.NewFeature(isoimage.NewStore(databasePool),
		isoimage.NewDatabaseTransactor(databasePool), directory, logger)
	auditLogs := auditlog.NewFeature(auditlog.NewStore(databasePool), directory, logger)
	webhooks := webhook.NewFeature(webhook.NewStore(databasePool),
		webhook.NewDatabaseTransactor(databasePool), directory, logger)
	people := identity.NewFeature(identity.FeatureParts{
		Directory: directory,
		Keys:      identity.NewKeyStore(databasePool),
		Changes:   identity.NewDatabaseKeyTransactor(databasePool),
		Audit:     auditlog.NewStore(databasePool),
		Contents:  identity.NewDatabaseSiteContents(databasePool),
		Logger:    logger,
	})

	handler := web.NewHandler(web.HandlerOptions{
		Logger:                  logger,
		AllowedCrossOriginHosts: settings.AllowedCrossOriginHosts,
		Authenticate:            auth.Authenticate(tokenVerifier, web.PathsWithoutAuthentication),
		Features: []web.Feature{
			web.NewHealthHandler(databasePool.Ping, directory.IsReachable),
			resourceTypes,
			resources,
			bookings,
			notifications,
			isoImages,
			auditLogs,
			webhooks,
			people,
		},
	})

	// The work the separate Java event processor used to do: announcing bookings that are
	// starting, ending or cancelled. It shares this process's database pool and directory, so
	// there is no longer a second service able to migrate the schema underneath this one.
	announcements, stopAnnouncing := context.WithCancel(context.Background())
	defer stopAnnouncing()
	go eventprocessor.NewProcessor(databasePool, directory, logger,
		settings.AnnounceInterval).Run(announcements)

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", settings.ServerPort),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	shutdownRequested := make(chan os.Signal, 1)
	signal.Notify(shutdownRequested, syscall.SIGINT, syscall.SIGTERM)

	serverFailed := make(chan error, 1)
	go func() {
		logger.Info("listening", slog.Int("server.port", settings.ServerPort))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverFailed <- err
		}
	}()

	select {
	case err := <-serverFailed:
		return err
	case <-shutdownRequested:
		logger.Info("shutting down, letting requests in flight finish")
	}

	// Stopped before the server, so a sweep cannot start a delivery the process will not be
	// around to finish.
	stopAnnouncing()

	shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), shutdownGracePeriod)
	defer cancelShutdown()

	return server.Shutdown(shutdownContext)
}
