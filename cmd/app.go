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
}

func NewApp() *App {
	return &App{}
}

func (a *App) Config() (*config.Config, error) {
	if a.cfg != nil {
		return a.cfg, nil
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load configuration: %w", err)
	}

	a.cfg = cfg
	return a.cfg, nil
}

// DB lazily opens the local SQLite database connection.
func (a *App) DB() (*sql.DB, error) {
	if a.db != nil {
		return a.db, nil
	}

	cfg, err := a.Config()
	if err != nil {
		return nil, err
	}

	database, err := db.OpenLocal(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to open local database: %w", err)
	}

	a.db = database
	return a.db, nil
}

// RemoteDB lazily opens the Turso Cloud database connection (used by `scrobbles db`).
func (a *App) RemoteDB() (*sql.DB, error) {
	if a.remoteDB != nil {
		return a.remoteDB, nil
	}

	cfg, err := a.Config()
	if err != nil {
		return nil, err
	}

	database, err := db.OpenRemote(cfg)
	if err != nil {
		return nil, err
	}

	a.remoteDB = database
	return a.remoteDB, nil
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

func (a *App) AliasService() (*service.AliasService, error) {
	if a.aliasSvc != nil {
		return a.aliasSvc, nil
	}

	aliasRepo, err := repository.NewAliasRepository("")
	if err != nil {
		return nil, fmt.Errorf("failed to initialize alias repository: %w", err)
	}

	svc, err := service.NewAliasService(aliasRepo)
	if err != nil {
		return nil, fmt.Errorf("failed to load alias configuration: %w", err)
	}

	a.aliasSvc = svc
	return a.aliasSvc, nil
}

func (a *App) ReplicaService() (*service.ReplicaService, error) {
	if a.replicaSvc != nil {
		return a.replicaSvc, nil
	}

	localDB, err := a.DB()
	if err != nil {
		return nil, err
	}

	remoteDB, err := a.RemoteDB()
	if err != nil {
		return nil, err
	}

	localRepo := repository.NewReplicaRepository(localDB)
	remoteRepo := repository.NewReplicaRepository(remoteDB)
	a.replicaSvc = service.NewReplicaService(localRepo, remoteRepo)
	return a.replicaSvc, nil
}

func (a *App) ScrobbleService() (*service.ScrobbleService, error) {
	if a.scrobbleSvc != nil {
		return a.scrobbleSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	scrobbleProv, err := a.ScrobbleProvider()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	repo := repository.NewScrobbleRepository(database)
	trackRepo := repository.NewTrackRepository(database)
	a.scrobbleSvc = service.NewScrobbleService(repo, trackRepo, scrobbleProv, aliasSvc)
	return a.scrobbleSvc, nil
}

func (a *App) InfoService() (*service.InfoService, error) {
	if a.infoSvc != nil {
		return a.infoSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	metaProv, err := a.MetadataProvider()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	repo := repository.NewInfoRepository(database)
	a.infoSvc = service.NewInfoService(repo, metaProv, aliasSvc)
	return a.infoSvc, nil
}

func (a *App) LatestService() (*service.LatestService, error) {
	if a.latestSvc != nil {
		return a.latestSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	repo := repository.NewLatestRepository(database)
	a.latestSvc = service.NewLatestService(repo, aliasSvc)
	return a.latestSvc, nil
}

func (a *App) LibraryService() (*service.LibraryService, error) {
	if a.librarySvc != nil {
		return a.librarySvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	repo := repository.NewLibraryRepository(database)
	a.librarySvc = service.NewLibraryService(repo, aliasSvc)
	return a.librarySvc, nil
}

func (a *App) MilestoneService() (*service.MilestoneService, error) {
	if a.milestoneSvc != nil {
		return a.milestoneSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	repo := repository.NewMilestoneRepository(database)
	a.milestoneSvc = service.NewMilestoneService(repo, aliasSvc)
	return a.milestoneSvc, nil
}

func (a *App) ResolverService() (*service.ResolverService, error) {
	if a.resolverSvc != nil {
		return a.resolverSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	metaProv, err := a.MetadataProvider()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	resolverRepo := repository.NewResolverRepository(database)
	trackRepo := repository.NewTrackRepository(database)
	a.resolverSvc = service.NewResolverService(resolverRepo, trackRepo, metaProv, aliasSvc)
	return a.resolverSvc, nil
}

func (a *App) StatsService() (*service.StatsService, error) {
	if a.statsSvc != nil {
		return a.statsSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	statsRepo := repository.NewStatsRepository(database)
	trackRepo := repository.NewTrackRepository(database)
	a.statsSvc = service.NewStatsService(statsRepo, trackRepo, aliasSvc)
	return a.statsSvc, nil
}

func (a *App) TopService() (*service.TopService, error) {
	if a.topSvc != nil {
		return a.topSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	repo := repository.NewTopRepository(database)
	a.topSvc = service.NewTopService(repo, aliasSvc)
	return a.topSvc, nil
}

func (a *App) WrappedService() (*service.WrappedService, error) {
	if a.wrappedSvc != nil {
		return a.wrappedSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	statsSvc, err := a.StatsService()
	if err != nil {
		return nil, err
	}

	topSvc, err := a.TopService()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	statsRepo := repository.NewStatsRepository(database)
	a.wrappedSvc = service.NewWrappedService(statsRepo, statsSvc, topSvc, aliasSvc)
	return a.wrappedSvc, nil
}

func (a *App) DedupeService() (*service.DedupeService, error) {
	if a.dedupeSvc != nil {
		return a.dedupeSvc, nil
	}

	database, err := a.DB()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	repo := repository.NewDedupeRepository(database)
	a.dedupeSvc = service.NewDedupeService(repo, aliasSvc)
	return a.dedupeSvc, nil
}

func (a *App) RemoteDedupeService() (*service.DedupeService, error) {
	if a.remoteDedupeSvc != nil {
		return a.remoteDedupeSvc, nil
	}

	remoteDB, err := a.RemoteDB()
	if err != nil {
		return nil, err
	}

	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, err
	}

	repo := repository.NewDedupeRepository(remoteDB)
	a.remoteDedupeSvc = service.NewDedupeService(repo, aliasSvc)
	return a.remoteDedupeSvc, nil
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
