package api

import (
	"os"
	"path/filepath"

	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func Default() *Api {
	builder := logger.DefaultLogger()
	if p := os.Getenv("LOG_PATH"); p != "" {
		builder = builder.LogFile(p)
	}
	lg := builder.Build()
	boltDB, err := db.NewBoltDB(collectionDBPath())
	if err != nil {
		elog.Panicf(elog.EIDFileNotFound, "failed to initialize BoltDB at '%s': %v", collectionDBPath(), err)
	}

	return &Api{
		db:     boltDB.DB(),
		logger: &lg,
	}
}

func collectionDBPath() string {
	if p := os.Getenv("BOLT_DB_PATH"); p != "" {
		return p
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "resource/db/collection.db"
	}
	return filepath.Join(configDir, "apitester", "collection.db")
}
