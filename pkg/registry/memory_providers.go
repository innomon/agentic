package registry

import (
	"context"

	"github.com/innomon/agentic/pkg/gnogent/storage"
	"github.com/innomon/agentic/pkg/memory"
	adkmemory "google.golang.org/adk/v2/memory"
)

func databaseMemoryCreator(_ context.Context, cfg *MemoryConfig) (adkmemory.Service, error) {
	return memory.OpenDatabaseMemoryServiceWithOptions(memory.Options{
		DBPath:     cfg.DBPath,
		DSN:        cfg.DSN,
		EnableWAL:  cfg.EnableWAL,
		SwarmTopic: cfg.SwarmTopic,
		SwarmPort:  cfg.SwarmPort,
		Bootstrap:  cfg.Bootstrap,
	})
}

func gnogentMemoryCreator(_ context.Context, cfg *MemoryConfig) (adkmemory.Service, error) {
	return storage.OpenGnogentMemoryService(storage.Options{
		DBPath:     cfg.DBPath,
		DSN:        cfg.DSN,
		EnableWAL:  cfg.EnableWAL,
		SwarmTopic: cfg.SwarmTopic,
		SwarmPort:  cfg.SwarmPort,
		Bootstrap:  cfg.Bootstrap,
	})
}

func init() {
	RegisterProvider("memory", "database", ProviderCreator[MemoryConfig, adkmemory.Service](databaseMemoryCreator))
	RegisterProvider("memory", "sqlite-p2p", ProviderCreator[MemoryConfig, adkmemory.Service](databaseMemoryCreator))
	RegisterProvider("memory", "gnogent", ProviderCreator[MemoryConfig, adkmemory.Service](gnogentMemoryCreator))
}
