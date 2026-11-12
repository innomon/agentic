package launcher

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/innomon/agentic/pkg/ahp/bridge"
	"github.com/innomon/agentic/pkg/ahp/server"
	"github.com/innomon/agentic/pkg/auth"

	adklauncher "google.golang.org/adk/v2/cmd/launcher"
	weblauncher "google.golang.org/adk/v2/cmd/launcher/web"
)

type ahpConfig struct {
	path string
}

type ahpLauncher struct {
	flags    *flag.FlagSet
	config   *ahpConfig
	verifier *auth.JWTVerifier
}

// Option configures an ahpLauncher.
type Option func(*ahpLauncher)

// WithVerifier sets the JWT verifier for the AHP sublauncher.
func WithVerifier(v *auth.JWTVerifier) Option {
	return func(l *ahpLauncher) {
		l.verifier = v
	}
}

// NewLauncher creates a new AHP web sublauncher that exposes the VS Code
// Agent Host Protocol on the web server router.
func NewLauncher(opts ...Option) weblauncher.Sublauncher {
	cfg := &ahpConfig{}
	fs := flag.NewFlagSet("ahp", flag.ContinueOnError)
	fs.StringVar(&cfg.path, "ahp-path", "/ahp", "AHP WebSocket and HTTP endpoint path")

	l := &ahpLauncher{
		flags:  fs,
		config: cfg,
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

func (l *ahpLauncher) Keyword() string { return "ahp" }

func (l *ahpLauncher) SimpleDescription() string {
	return "adds VS Code Agent Host Protocol (AHP) gateway for editor communication"
}

func (l *ahpLauncher) CommandLineSyntax() string {
	return "  -ahp-path string  AHP endpoint path (default \"/ahp\")\n"
}

func (l *ahpLauncher) Parse(args []string) ([]string, error) {
	if err := l.flags.Parse(args); err != nil {
		return nil, fmt.Errorf("failed to parse ahp flags: %w", err)
	}
	return l.flags.Args(), nil
}

func (l *ahpLauncher) SetupSubrouters(router *mux.Router, config *adklauncher.Config) error {
	b, err := bridge.New(bridge.Config{
		LauncherConfig: config,
	})
	if err != nil {
		return fmt.Errorf("creating ahp agent bridge: %w", err)
	}

	srv := server.New(b, server.Config{
		Path:     l.config.path,
		Verifier: l.verifier,
	})

	router.HandleFunc(l.config.path, func(w http.ResponseWriter, r *http.Request) {
		srv.ServeHTTP(w, r)
	})

	log.Printf("ahp: VS Code Agent Host Protocol sublauncher registered at %s", l.config.path)
	return nil
}

func (l *ahpLauncher) UserMessage(webURL string, printer func(v ...any)) {
	printer(fmt.Sprintf("  ahp:       VS Code Agent Host Protocol at %s%s", webURL, l.config.path))
	log.Printf("ahp: gateway ready at %s", l.config.path)
}
