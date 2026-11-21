package registry

import (
	"context"

	"github.com/innomon/agentic/pkg/gnogent/storage"
	"google.golang.org/adk/v2/session"
)

func sqliteP2PSessionCreator(_ context.Context, cfg *SessionConfig) (session.Service, error) {
	return storage.OpenGnogentSessionService(storage.Options{
		DBPath:     cfg.DBPath,
		DSN:        cfg.DSN,
		EnableWAL:  cfg.EnableWAL,
		SwarmTopic: cfg.SwarmTopic,
		SwarmPort:  cfg.SwarmPort,
		Bootstrap:  cfg.Bootstrap,
	})
}

func init() {
	RegisterProvider("session", "database", ProviderCreator[SessionConfig, session.Service](sqliteP2PSessionCreator))
	RegisterProvider("session", "sqlite-p2p", ProviderCreator[SessionConfig, session.Service](sqliteP2PSessionCreator))
	RegisterProvider("session", "gnogent", ProviderCreator[SessionConfig, session.Service](sqliteP2PSessionCreator))
}
