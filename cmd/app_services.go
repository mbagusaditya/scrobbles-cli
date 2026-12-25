package cmd

import (
	"database/sql"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/model"
	"github.com/mbagusaditya/scrobbles-cli/internal/repository"
	"github.com/mbagusaditya/scrobbles-cli/internal/service"
)

func (a *App) dbAndAlias() (*sql.DB, *service.AliasService, error) {
	database, err := a.DB()
	if err != nil {
		return nil, nil, err
	}
	aliasSvc, err := a.AliasService()
	if err != nil {
		return nil, nil, err
	}
	return database, aliasSvc, nil
}

func (a *App) AliasService() (*service.AliasService, error) {
	return lazyInit(&a.aliasSvc, func() (*service.AliasService, error) {
		database, err := a.DB()
		if err != nil {
			return nil, err
		}
		aliasRepo := repository.NewAliasRepository(database)
		svc, err := service.NewAliasService(aliasRepo)
		if err != nil {
			return nil, fmt.Errorf("failed to load alias configuration: %w", err)
		}
		return svc, nil
	})
}

func (a *App) AliasSuggestService() (*service.AliasSuggestService, error) {
	database, aliasSvc, err := a.dbAndAlias()
	if err != nil {
		return nil, err
	}
	return service.NewAliasSuggestService(repository.NewAliasSuggestRepository(database), aliasSvc), nil
}

func (a *App) ReplicaService() (*service.ReplicaService, error) {
	return lazyInit(&a.replicaSvc, func() (*service.ReplicaService, error) {
		localDB, err := a.DB()
		if err != nil {
			return nil, err
		}
		remoteDB, err := a.RemoteDB()
		if err != nil {
			return nil, err
		}
		return service.NewReplicaService(
			repository.NewReplicaRepository(localDB),
			repository.NewReplicaRepository(remoteDB),
		), nil
	})
}

func (a *App) ScrobbleService() (*service.ScrobbleService, error) {
	return lazyInit(&a.scrobbleSvc, func() (*service.ScrobbleService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		scrobbleProv, err := a.ScrobbleProvider()
		if err != nil {
			return nil, err
		}
		return service.NewScrobbleService(
			repository.NewScrobbleRepository(database),
			repository.NewTrackRepository(database),
			scrobbleProv,
			aliasSvc,
		), nil
	})
}

func (a *App) InfoService() (*service.InfoService, error) {
	return lazyInit(&a.infoSvc, func() (*service.InfoService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewInfoService(repository.NewInfoRepository(database), aliasSvc), nil
	})
}

func (a *App) LatestService() (*service.LatestService, error) {
	return lazyInit(&a.latestSvc, func() (*service.LatestService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewLatestService(repository.NewLatestRepository(database), aliasSvc), nil
	})
}

func (a *App) LibraryService() (*service.LibraryService, error) {
	return lazyInit(&a.librarySvc, func() (*service.LibraryService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewLibraryService(repository.NewLibraryRepository(database), aliasSvc), nil
	})
}

func (a *App) MilestoneService() (*service.MilestoneService, error) {
	return lazyInit(&a.milestoneSvc, func() (*service.MilestoneService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewMilestoneService(repository.NewMilestoneRepository(database), aliasSvc), nil
	})
}

func (a *App) ResolverService() (*service.ResolverService, error) {
	return lazyInit(&a.resolverSvc, func() (*service.ResolverService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		metaProv, err := a.MetadataProvider()
		if err != nil {
			return nil, err
		}
		return service.NewResolverService(
			repository.NewResolverRepository(database),
			repository.NewTrackRepository(database),
			metaProv,
			aliasSvc,
		), nil
	})
}

func (a *App) StatsService() (*service.StatsService, error) {
	return lazyInit(&a.statsSvc, func() (*service.StatsService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewStatsService(
			repository.NewStatsRepository(database),
			repository.NewTrackRepository(database),
			aliasSvc,
		), nil
	})
}

func (a *App) TopService() (*service.TopService, error) {
	return lazyInit(&a.topSvc, func() (*service.TopService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewTopService(repository.NewTopRepository(database), aliasSvc), nil
	})
}

func (a *App) WrappedService() (*service.WrappedService, error) {
	return lazyInit(&a.wrappedSvc, func() (*service.WrappedService, error) {
		database, aliasSvc, err := a.dbAndAlias()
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
		return service.NewWrappedService(repository.NewStatsRepository(database), statsSvc, topSvc, aliasSvc), nil
	})
}

func (a *App) DedupeService() (*service.DedupeService, error) {
	return lazyInit(&a.dedupeSvc, func() (*service.DedupeService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewDedupeService(repository.NewDedupeRepository(database), aliasSvc), nil
	})
}

func (a *App) RemoteDedupeService() (*service.DedupeService, error) {
	return lazyInit(&a.remoteDedupeSvc, func() (*service.DedupeService, error) {
		remoteDB, err := a.RemoteDB()
		if err != nil {
			return nil, err
		}
		aliasSvc, err := a.AliasService()
		if err != nil {
			return nil, err
		}
		return service.NewDedupeService(repository.NewDedupeRepository(remoteDB), aliasSvc), nil
	})
}

func (a *App) PruneService() (*service.PruneService, error) {
	return lazyInit(&a.pruneSvc, func() (*service.PruneService, error) {
		database, err := a.DB()
		if err != nil {
			return nil, err
		}
		return service.NewPruneService(repository.NewPruneRepository(database)), nil
	})
}

func (a *App) ResetService(target model.ResetTarget) (*service.ResetService, error) {
	if target == model.ResetTargetTurso {
		return lazyInit(&a.remoteResetSvc, func() (*service.ResetService, error) {
			remoteDB, err := a.RemoteDB()
			if err != nil {
				return nil, err
			}
			return service.NewResetService(repository.NewResetRepository(remoteDB)), nil
		})
	}
	return lazyInit(&a.localResetSvc, func() (*service.ResetService, error) {
		database, err := a.DB()
		if err != nil {
			return nil, err
		}
		return service.NewResetService(repository.NewResetRepository(database)), nil
	})
}

func (a *App) DailyService() (*service.DailyService, error) {
	return lazyInit(&a.dailySvc, func() (*service.DailyService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewDailyService(repository.NewDailyRepository(database), aliasSvc), nil
	})
}

func (a *App) OverdueService() (*service.OverdueService, error) {
	return lazyInit(&a.overdueSvc, func() (*service.OverdueService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewOverdueService(repository.NewOverdueRepository(database), aliasSvc), nil
	})
}

func (a *App) TrajectoryService() (*service.TrajectoryService, error) {
	return lazyInit(&a.trajectorySvc, func() (*service.TrajectoryService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewTrajectoryService(repository.NewTrajectoryRepository(database), aliasSvc), nil
	})
}

func (a *App) ErasService() (*service.ErasService, error) {
	return lazyInit(&a.erasSvc, func() (*service.ErasService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewErasService(repository.NewErasRepository(database), aliasSvc), nil
	})
}

func (a *App) DiversityService() (*service.DiversityService, error) {
	return lazyInit(&a.diversitySvc, func() (*service.DiversityService, error) {
		database, aliasSvc, err := a.dbAndAlias()
		if err != nil {
			return nil, err
		}
		return service.NewDiversityService(repository.NewDiversityRepository(database), aliasSvc), nil
	})
}
