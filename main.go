package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	ahpbridge "github.com/innomon/agentic/pkg/ahp/bridge"
	ahplauncher "github.com/innomon/agentic/pkg/ahp/launcher"
	ahpstdio "github.com/innomon/agentic/pkg/ahp/stdio"
	"github.com/innomon/agentic/pkg/auth"
	"github.com/innomon/agentic/pkg/config"
	"github.com/innomon/agentic/pkg/console"
	"github.com/innomon/agentic/pkg/logger"
	_ "github.com/innomon/agentic/pkg/alwaysonmem"
	_ "github.com/innomon/agentic/pkg/fsread"
	_ "github.com/innomon/agentic/pkg/gnogent"
	_ "github.com/innomon/agentic/pkg/hipporag"
	_ "github.com/innomon/agentic/pkg/ml"
	_ "github.com/innomon/agentic/pkg/okf"
	openclawlauncher "github.com/innomon/agentic/pkg/openclaw/launcher"
	_ "github.com/innomon/agentic/pkg/prologmem"
	"github.com/innomon/agentic/pkg/registry"
	_ "github.com/innomon/agentic/pkg/routing"
	_ "github.com/innomon/agentic/pkg/wasm"
	_ "github.com/innomon/agentic/pkg/workspace"

	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"google.golang.org/adk/v2/agent"
	adklauncher "google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/universal"
	"google.golang.org/adk/v2/cmd/launcher/web"
	"google.golang.org/adk/v2/cmd/launcher/web/a2a"
	"google.golang.org/adk/v2/cmd/launcher/web/api"
	"google.golang.org/adk/v2/cmd/launcher/web/webui"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	openClaw := flag.Bool("openclaw", false, "add openclaw launcher")
	webUI := flag.Bool("webui", false, "add webui launcher")
	a2aFlag := flag.Bool("a2a", false, "add a2a launcher")
	consoleFlag := flag.Bool("console", false, "add console launcher")
	ahpFlag := flag.Bool("ahp", false, "add VS Code Agent Host Protocol (AHP) launcher")
	ahpStdioFlag := flag.Bool("ahp-stdio", false, "run VS Code Agent Host Protocol over stdio")
	apiFlag := flag.Bool("api", true, "add api launcher")
	exportGraph := flag.Bool("export-graph", false, "export workflow graph to Mermaid format and exit")
	runMsg := flag.String("run", "", "run a single message and exit")
	sessionFlag := flag.String("session", "default-session", "session id for execution and workspace persistence")
	verboseFlag := flag.Bool("verbose", false, "enable verbose output and tool call traces")
	host := flag.String("host", "localhost", "host to use for api_server_address and webui_address (e.g. your local IP)")
	port := flag.Int("port", 8080, "port to listen on")
	flag.Parse()

	var cfg *config.Config
	var err error
	var largs = 0
	args := flag.Args()

	if len(args) > 1 && (strings.HasSuffix(args[1], ".yml") || strings.HasSuffix(args[1], ".yaml")) {
		cfg, err = config.Load(args[1])
		if err != nil {
			log.Fatalf("Failed to load config: %v", err)
		}
		args = append(args[:1], args[2:]...)
	} else if len(args) > 0 && (strings.HasSuffix(args[0], ".yml") || strings.HasSuffix(args[0], ".yaml")) {
		cfg, err = config.Load(args[0])
		if err != nil {
			log.Fatalf("Failed to load config: %v", err)
		}
		largs = 1
	} else {
		cfg, err = config.LoadDefault()
		if err != nil {
			log.Fatalf("Failed to load config: %v", err)
		}
	}

	// Initialize structured logger
	logCfg := logger.Config{
		Level:          "INFO",
		ConsoleEnabled: true,
		FileEnabled:    false,
	}
	if cfg.Logging != nil {
		logCfg.Level = cfg.Logging.Level
		logCfg.ConsoleEnabled = cfg.Logging.Console
		logCfg.FileEnabled = cfg.Logging.File
		logCfg.Dir = cfg.Logging.Dir
		logCfg.FileName = cfg.Logging.Filename
		logCfg.MaxSizeMB = cfg.Logging.MaxSizeMB
		logCfg.MaxBackups = cfg.Logging.MaxBackups
	}
	if _, err := logger.Init(logCfg); err != nil {
		log.Fatalf("Failed to initialize structured logger: %v", err)
	}

	// Redirect standard log library to our structured logger
	log.SetFlags(0)
	log.SetOutput(slog.NewLogLogger(logger.Log.Handler(), slog.LevelInfo).Writer())

	if *exportGraph {
		for name, agentEntry := range cfg.Agents {
			if agentEntry.Type == "workflow" {
				if wfCfg, ok := agentEntry.Config.(*registry.WorkflowAgentConfig); ok {
					fmt.Printf("Workflow %q:\n%s\n", name, wfCfg.ExportMermaid(name))
				}
			}
		}
		return
	}

	if *runMsg != "" {
		reg := registry.New(cfg)
		defer func() {
			if err := reg.Close(); err != nil {
				log.Printf("Error closing registry: %v", err)
			}
		}()

		launcherConfig, err := reg.BuildLauncherConfig(ctx)
		if err != nil {
			log.Fatalf("Failed to build launcher config: %v", err)
		}

		sessionService := launcherConfig.SessionService
		if sessionService == nil {
			sessionService = session.InMemoryService()
		}

		const (
			appName = "Agentic"
			userID  = "default-user"
		)
		sessionID := *sessionFlag

		_, err = sessionService.Get(ctx, &session.GetRequest{
			AppName:   appName,
			UserID:    userID,
			SessionID: sessionID,
		})
		if err != nil {
			_, err = sessionService.Create(ctx, &session.CreateRequest{
				AppName:   appName,
				UserID:    userID,
				SessionID: sessionID,
			})
			if err != nil {
				log.Fatalf("Failed to create session: %v", err)
			}
		}

		r, err := runner.New(runner.Config{
			AppName:         appName,
			Agent:           launcherConfig.AgentLoader.RootAgent(),
			SessionService:  sessionService,
			ArtifactService: launcherConfig.ArtifactService,
			MemoryService:   launcherConfig.MemoryService,
			PluginConfig:    launcherConfig.PluginConfig,
		})
		if err != nil {
			log.Fatalf("Failed to create runner: %v", err)
		}

		userMsg := genai.NewContentFromText(*runMsg, genai.RoleUser)
		prevText := ""
		for ev, err := range r.Run(ctx, userID, sessionID, userMsg, agent.RunConfig{
			StreamingMode: agent.StreamingModeSSE,
		}) {
			if err != nil {
				log.Fatalf("Run error: %v", err)
			}
			if ev.Content != nil {
				for _, p := range ev.Content.Parts {
					if *verboseFlag {
						if p.FunctionCall != nil {
							fmt.Printf("\n[tool_call] %s(%v)\n", p.FunctionCall.Name, p.FunctionCall.Args)
						}
						if p.FunctionResponse != nil {
							fmt.Printf("\n[tool_response] %s => %v\n", p.FunctionResponse.Name, p.FunctionResponse.Response)
						}
					}
					if p.Text != "" {
						if !ev.IsFinalResponse() {
							fmt.Print(p.Text)
							prevText += p.Text
						} else if p.Text != prevText {
							fmt.Print(p.Text)
						}
					}
				}
				if ev.IsFinalResponse() {
					prevText = ""
				}
			}
		}
		fmt.Println()
		return
	}

	if *openClaw {
		cfg.OpenClaw = true
	}
	if *webUI {
		cfg.WebUI = true
	}
	if *a2aFlag {
		cfg.A2A = true
	}
	if *consoleFlag {
		cfg.Console = true
	}
	if *ahpFlag {
		cfg.AHP = true
	}
	if *ahpStdioFlag {
		cfg.AHPStdio = true
	}

	reg := registry.New(cfg)
	defer func() {
		if r := recover(); r != nil {
			log.Printf("Recovered from panic: %v", r)
		}
		if err := reg.Close(); err != nil {
			log.Printf("Error closing registry: %v", err)
		}
	}()

	launcherConfig, err := reg.BuildLauncherConfig(ctx)
	if err != nil {
		log.Fatalf("Failed to build launcher config: %v", err)
	}

	var verifier *auth.JWTVerifier
	if authCfg := reg.Config().Auth; authCfg != nil && authCfg.JWT != nil {
		jwt := authCfg.JWT
		var err error
		verifier, err = auth.NewJWTVerifier(jwt.PublicKeyPath, jwt.Issuer, jwt.Audience)
		if err != nil {
			log.Fatalf("Failed to create JWT verifier: %v", err)
		}
		launcherConfig.A2AOptions = append(launcherConfig.A2AOptions, a2asrv.WithCallInterceptors(&auth.JWTInterceptor{Verifier: verifier}))
		log.Printf("JWT authentication enabled (issuer=%s, audience=%s)", jwt.Issuer, jwt.Audience)
	}

	if cfg.AHPStdio || (len(args[largs:]) > 0 && args[largs] == "ahp-stdio") {
		b, err := ahpbridge.New(ahpbridge.Config{
			LauncherConfig: launcherConfig,
		})
		if err != nil {
			log.Fatalf("Failed to create AHP bridge: %v", err)
		}
		runner := ahpstdio.NewRunner(b, os.Stdin, os.Stdout)
		if err := runner.Run(ctx); err != nil {
			log.Fatalf("AHP Stdio error: %v", err)
		}
		return
	}

	var webSublaunchers []web.Sublauncher

	if *apiFlag {
		webSublaunchers = append(webSublaunchers, api.NewLauncher())
	}
	if cfg.OpenClaw {
		webSublaunchers = append(webSublaunchers, openclawlauncher.NewLauncher())
	}
	if cfg.AHP {
		var ahpOpts []ahplauncher.Option
		if verifier != nil {
			ahpOpts = append(ahpOpts, ahplauncher.WithVerifier(verifier))
		}
		webSublaunchers = append(webSublaunchers, ahplauncher.NewLauncher(ahpOpts...))
	}
	if cfg.WebUI {
		webSublaunchers = append(webSublaunchers, webui.NewLauncher())
	}
	if cfg.A2A {
		webSublaunchers = append(webSublaunchers, a2a.NewLauncher())
	}

	var launchers []adklauncher.SubLauncher
	if cfg.Console {
		launchers = append(launchers, console.New())
	}
	launchers = append(launchers, web.NewLauncher(webSublaunchers...))

	l := universal.NewLauncher(launchers...)

	// Build the command list with flags associated with their respective launchers
	hostVal := *host
	portVal := *port

	var remainingArgs []string

	if len(args[largs:]) == 0 {
		// Default launch: web [flags] api [flags] webui [flags]
		remainingArgs = append(remainingArgs, "web", fmt.Sprintf("-port=%d", portVal))

		if *apiFlag {
			remainingArgs = append(remainingArgs, "api")
			if cfg.WebUI {
				remainingArgs = append(remainingArgs, fmt.Sprintf("-webui_address=http://%s:%d", hostVal, portVal))
			}
		}
		if cfg.OpenClaw {
			remainingArgs = append(remainingArgs, "openclaw")
		}
		if cfg.AHP {
			remainingArgs = append(remainingArgs, "ahp")
		}
		if cfg.WebUI {
			remainingArgs = append(remainingArgs, "webui")
			if *apiFlag {
				remainingArgs = append(remainingArgs, fmt.Sprintf("-api_server_address=http://%s:%d/api", hostVal, portVal))
			}
		}
		if cfg.A2A {
			remainingArgs = append(remainingArgs, "a2a")
		}
	} else {
		// User provided custom arguments
		remainingArgs = args[largs:]

		// If the user didn't provide host/port flags, we might still want to inject them
		// but it's trickier here. For now, let's keep it simple and only inject if no args.
		// However, the user specifically asked for -host to work with -webui.
	}

	if err := l.Execute(ctx, launcherConfig, remainingArgs); err != nil {
		log.Fatalf("Launcher error: %v\n\n%s", err, l.CommandLineSyntax())
	}
}
