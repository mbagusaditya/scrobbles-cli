package cmd

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/mbagusaditya/scrobbles-cli/internal/config"
	"github.com/mbagusaditya/scrobbles-cli/internal/db"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider/lastfm"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider/listenbrainz"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider/rocksky"
	"github.com/mbagusaditya/scrobbles-cli/internal/provider/tealfm"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
)

type App struct {
	cfg              *config.Config
	db               *sql.DB
	remoteDB         *sql.DB
	scrobbleProvider provider.ScrobbleProvider
	metadataProvider provider.MetadataProvider

	aliasSvc        *service.AliasService
	replicaSvc      *service.ReplicaService
	scrobbleSvc     *service.ScrobbleService
	infoSvc         *service.InfoService
	latestSvc       *service.LatestService
	librarySvc      *service.LibraryService
	milestoneSvc    *service.MilestoneService
	resolverSvc     *service.ResolverService
	statsSvc        *service.StatsService
	topSvc          *service.TopService
	wrappedSvc      *service.WrappedService
	dedupeSvc       *service.DedupeService
	remoteDedupeSvc *service.DedupeService
	pruneSvc        *service.PruneService
	localResetSvc   *service.ResetService
	remoteResetSvc  *service.ResetService
	durationSvc     *service.DurationService
	dailySvc        *service.DailyService
	overdueSvc      *service.OverdueService
	trajectorySvc   *service.TrajectoryService
	erasSvc         *service.ErasService
	diversitySvc    *service.DiversityService
}

func NewApp() *App {
	return &App{}
}

func lazyInit[T any](slot **T, initFn func() (*T, error)) (*T, error) {
	if *slot != nil {
		return *slot, nil
	}
	v, err := initFn()
	if err != nil {
		return nil, err
	}
	*slot = v
	return v, nil
}

func (a *App) Config() (*config.Config, error) {
	return lazyInit(&a.cfg, func() (*config.Config, error) {
		cfg, err := config.Load()
		if err != nil {
			return nil, fmt.Errorf("failed to load configuration: %w", err)
		}
		return cfg, nil
	})
}

// DB lazily opens the local SQLite database connection.
func (a *App) DB() (*sql.DB, error) {
	return lazyInit(&a.db, func() (*sql.DB, error) {
		cfg, err := a.Config()
		if err != nil {
			return nil, err
		}
		database, err := db.OpenLocal(cfg)
		if err != nil {
			return nil, fmt.Errorf("failed to open local database: %w", err)
		}
		return database, nil
	})
}

// RemoteDB lazily opens the Turso Cloud database connection (used by `scrobbles db`).
func (a *App) RemoteDB() (*sql.DB, error) {
	return lazyInit(&a.remoteDB, func() (*sql.DB, error) {
		cfg, err := a.Config()
		if err != nil {
			return nil, err
		}
		return db.OpenRemote(cfg)
	})
}

// ScrobbleProvider builds the active ScrobbleProvider selected in configuration.
func (a *App) ScrobbleProvider() (provider.ScrobbleProvider, error) {
	if a.scrobbleProvider != nil {
		return a.scrobbleProvider, nil
	}

	cfg, err := a.Config()
	if err != nil {
		return nil, err
	}

	switch strings.ToUpper(strings.TrimSpace(cfg.Source)) {
	case "", provider.SourceListenBrainz:
		if strings.TrimSpace(cfg.ListenBrainz.Username) == "" {
			return nil, fmt.Errorf("%w: listenbrainz.username is not set (run: scrobbles config listenbrainz.username=<username>)", provider.ErrInvalidConfig)
		}
		a.scrobbleProvider = listenbrainz.NewClient(cfg.ListenBrainz.Username, cfg.ListenBrainz.Token, nil)

	case provider.SourceTealFM:
		if strings.TrimSpace(cfg.TealFM.Identifier) == "" {
			return nil, fmt.Errorf("%w: tealfm.identifier is not set (run: scrobbles config tealfm.identifier=<handle-or-did>)", provider.ErrInvalidConfig)
		}
		a.scrobbleProvider = tealfm.NewClient(cfg.TealFM.Identifier, cfg.TealFM.PDSURL, nil)

	case provider.SourceRocksky:
		if strings.TrimSpace(cfg.Rocksky.Identifier) == "" {
			return nil, fmt.Errorf("%w: rocksky.identifier is not set (run: scrobbles config rocksky.identifier=<handle-or-did>)", provider.ErrInvalidConfig)
		}
		a.scrobbleProvider = rocksky.NewClient(cfg.Rocksky.Identifier, cfg.Rocksky.PDSURL, nil)

	case provider.SourceLastFM:
		if strings.TrimSpace(cfg.LastFM.APIKey) == "" || strings.TrimSpace(cfg.LastFM.Username) == "" {
			return nil, fmt.Errorf("%w: lastfm.api_key and lastfm.username are required for LASTFM source", provider.ErrInvalidConfig)
		}
		a.scrobbleProvider = lastfm.NewClient(cfg.LastFM.APIKey, cfg.LastFM.Username, nil)

	default:
		return nil, fmt.Errorf("%w: unsupported scrobble source %q", provider.ErrInvalidConfig, cfg.Source)
	}

	return a.scrobbleProvider, nil
}

// MetadataProvider builds the public catalog metadata provider (ListenBrainz / MusicBrainz).
func (a *App) MetadataProvider() (provider.MetadataProvider, error) {
	if a.metadataProvider != nil {
		return a.metadataProvider, nil
	}

	cfg, err := a.Config()
	if err != nil {
		return nil, err
	}

	a.metadataProvider = listenbrainz.NewClient(cfg.ListenBrainz.Username, cfg.ListenBrainz.Token, nil)
	return a.metadataProvider, nil
}

// Close closes all opened local and remote database connections.
func (a *App) Close() error {
	var errs []error
	if a.db != nil {
		if err := a.db.Close(); err != nil {
			errs = append(errs, err)
		}
		a.db = nil
	}
	if a.remoteDB != nil {
		if err := a.remoteDB.Close(); err != nil {
			errs = append(errs, err)
		}
		a.remoteDB = nil
	}
	return errors.Join(errs...)
}

func (a *App) DurationService() (*service.DurationService, error) {
	return lazyInit(&a.durationSvc, func() (*service.DurationService, error) {
		database, err := a.DB()
		if err != nil {
			return nil, err
		}
		return service.NewDurationService(repository.NewDurationRepository(database)), nil
	})
}
