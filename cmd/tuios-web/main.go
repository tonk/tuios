// Package main implements tuios-web - a web-based terminal server for TUIOS.
// This uses the sip library to serve TUIOS through the browser.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/Gaurav-Gosain/sip"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/fang"
	"github.com/spf13/cobra"
	"github.com/tonk/tuios/internal/app"
	"github.com/tonk/tuios/internal/config"
	"github.com/tonk/tuios/internal/input"
	"github.com/tonk/tuios/internal/pamauth"
	"github.com/tonk/tuios/internal/session"
)

// Version information (set by goreleaser)
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
	builtBy = "unknown"
)

// Command-line flags
var (
	webPort           string
	webHost           string
	webReadOnly       bool
	webMaxConnections int
	webTLSCert        string
	webTLSKey         string
	webAutoTLS        bool
	webInsecure       bool
	webTouch          string
	webConfigPath     string
	webFontFamily     string
	webFontPath       string
	webPAMAuth        bool
	webPAMSocket      string
	webWebSettings    bool
	webAllowAnon      bool
	// TUIOS forwarded flags
	debugMode         bool
	asciiOnly         bool
	themeName         string
	borderStyle       string
	dockbarPosition   string
	hideWindowButtons bool
	scrollbackLines   int
	showKeys          bool
	noAnimations      bool
	// Daemon mode flags
	defaultSession string
	ephemeralMode  bool
)

// webServerConfig holds the server-wide configuration
var webServerConfig struct {
	defaultSession string
	ephemeral      bool
	version        string
}

// loadWebUserConfig loads the user config from webConfigPath when --config was
// given, otherwise from the default XDG location.
func loadWebUserConfig() (*config.UserConfig, error) {
	if webConfigPath != "" {
		return config.ReloadConfig(webConfigPath)
	}
	return config.LoadUserConfig()
}

func main() {
	app.Version = version
	app.BuildDate = date
	rootCmd := &cobra.Command{
		Use:   "tuios-web",
		Short: "Web-based terminal server for TUIOS",
		Long: `tuios-web - Web Terminal Server for TUIOS

Serves TUIOS through the browser with full terminal emulation capabilities.
Powered by sip (github.com/Gaurav-Gosain/sip).

Server features:
  - Dual protocol support: WebTransport (HTTP/3 over QUIC) for low latency
    with automatic WebSocket fallback for broader compatibility
  - HTTPS from a self-signed certificate tuios-web generates and keeps
    (--auto-tls), or from your own (--cert/--key). A bind to a LAN address
    requires one of them unless you opt into clear text with --insecure
  - Configurable host, port, read-only mode, and connection limits
  - All TUIOS flags forwarded to spawned instances (theme, show-keys, etc.)
  - Structured logging with charmbracelet/log
  - Persistent sessions via daemon mode (default) with multi-client support

Client features:
  - WebGL-accelerated rendering via xterm.js for smooth 60fps output
  - Bundled JetBrains Mono Nerd Font for proper icon display
  - Settings panel for transport, renderer, and font size preferences
  - Cell-based mouse event deduplication reducing network traffic by 80-95%
  - requestAnimationFrame batching for efficient screen updates
  - Automatic reconnection with exponential backoff`,
		Example: `  # Start web server on default port (7681)
  tuios-web

  # Start on custom port
  tuios-web --port 8080

  # Reach the server from a phone on the same network, over TLS
  tuios-web --host 0.0.0.0 --auto-tls

  # Same, from a certificate you already have
  tuios-web --host 0.0.0.0 --cert cert.pem --key key.pem

  # Same, on a network you trust, with nothing encrypted
  tuios-web --host 0.0.0.0 --insecure

  # Start with show-keys overlay
  tuios-web --show-keys

  # Start with a specific theme
  tuios-web --theme dracula

  # Start in read-only mode (view only)
  tuios-web --read-only

  # Limit concurrent connections
  tuios-web --max-connections 10

  # All clients share a single session
  tuios-web --default-session shared

  # Use ephemeral mode (no session persistence)
  tuios-web --ephemeral`,
		Version: version,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runWebServer()
		},
		SilenceUsage: true,
	}

	// Web server flags
	rootCmd.Flags().StringVar(&webPort, "port", "7681", "Web server port")
	rootCmd.Flags().StringVar(&webHost, "host", "localhost", "Web server host")
	rootCmd.Flags().BoolVar(&webReadOnly, "read-only", false, "Disable input from clients (view only)")
	rootCmd.Flags().IntVar(&webMaxConnections, "max-connections", 0, "Maximum concurrent connections (0 = unlimited)")
	rootCmd.Flags().StringVar(&webTLSCert, "cert", "", "Path to a TLS certificate in PEM form (serves HTTPS; required to bind a non-loopback host)")
	rootCmd.Flags().StringVar(&webTLSKey, "key", "", "Path to the TLS private key in PEM form (required with --cert)")
	rootCmd.Flags().BoolVar(&webAutoTLS, "auto-tls", false, "Serve HTTPS from a self-signed certificate tuios-web generates and keeps (see `tuios-web cert`)")
	rootCmd.Flags().BoolVar(&webInsecure, "insecure", false, "Serve a non-loopback host over plain HTTP, sending every keystroke unencrypted (trusted networks only)")
	registerCertFlags(rootCmd)
	rootCmd.Flags().StringVar(&webTouch, "touch", "auto", "Whether a client is driven by a finger, which widens the gestures aimed at a single cell: auto, on, off")
	rootCmd.Flags().StringVar(&webConfigPath, "config", "", "Path to a config.toml file to use instead of the default (~/.config/tuios/config.toml)")
	rootCmd.Flags().StringVar(&webUserConfigDir, "user-config-dir", "", "Directory where each PAM-authenticated user's settings from the settings page are saved, one <username>.toml each (default: $STATE_DIRECTORY/users, else the XDG state home)")
	rootCmd.Flags().StringVar(&webFontFamily, "font-family", "", "CSS font-family for the browser terminal, or a bundled font name (saucecodepro, saucecodeprosemibold, freemono, freemonobold, sourcecodepro, sourcecodeprobold). Default: the bundled JetBrains Mono Nerd Font")
	rootCmd.Flags().StringVar(&webFontPath, "font-path", "", "Path to a custom font file (.ttf, .otf, .woff, .woff2) to serve and register as --font-family")
	rootCmd.Flags().BoolVar(&webPAMAuth, "pam-auth", false, "Require PAM login (username/password) before serving a connection; each trainee gets their own session running as their own Unix account. Off by default. Needs a separately-run pam-helper process; see pam-helper/README.md")
	rootCmd.Flags().StringVar(&webPAMSocket, "pam-socket", pamauth.DefaultSocketPath, "Path to the pam-helper's Unix socket")
	rootCmd.Flags().BoolVar(&webWebSettings, "web-settings", false, "Add a Theme and Font Family picker to the browser's settings panel. Off by default: it costs real WebTransport (falls back to WebSocket), since adding to sip's settings panel needs the same front-door proxy --pam-auth uses")
	rootCmd.Flags().BoolVar(&webAllowAnon, "allow-unauthenticated", false, "Serve a non-loopback host without --pam-auth, giving everyone on the network an unauthenticated terminal as this account (trusted networks only)")

	// Daemon mode flags
	rootCmd.Flags().StringVar(&defaultSession, "default-session", "", "Default session name for all connections (creates shared session)")
	rootCmd.Flags().BoolVar(&ephemeralMode, "ephemeral", false, "Disable daemon mode (sessions don't persist)")

	// TUIOS forwarded flags
	rootCmd.Flags().BoolVar(&debugMode, "debug", false, "Enable debug logging")
	rootCmd.Flags().BoolVar(&asciiOnly, "ascii-only", false, "Use ASCII characters instead of Nerd Font icons")
	rootCmd.Flags().StringVar(&themeName, "theme", "", "Color theme to use (e.g., dracula, nord, tokyonight)")
	rootCmd.Flags().StringVar(&borderStyle, "border-style", "", "Window border style: rounded, normal, thick, double, hidden, block, ascii, outer-half-block, inner-half-block")
	rootCmd.Flags().StringVar(&dockbarPosition, "dockbar-position", "", "Dockbar position: bottom, top, hidden")
	rootCmd.Flags().BoolVar(&hideWindowButtons, "hide-window-buttons", false, "Hide window control buttons (minimize, maximize, close)")
	rootCmd.Flags().IntVar(&scrollbackLines, "scrollback-lines", 0, "Number of lines to keep in scrollback buffer (default: 10000, min: 100, max: 10000000, -1: unlimited)")
	rootCmd.Flags().BoolVar(&showKeys, "show-keys", false, "Enable showkeys overlay to display pressed keys")
	rootCmd.Flags().BoolVar(&noAnimations, "no-animations", false, "Disable UI animations for instant transitions")

	rootCmd.AddCommand(newCertCmd())

	// Execute with fang
	if err := fang.Execute(
		context.Background(),
		rootCmd,
		fang.WithVersion(fmt.Sprintf("%s\nCommit: %s\nBuilt: %s\nBy: %s", version, commit, date, builtBy)),
	); err != nil {
		os.Exit(1)
	}
}

func runWebServer() error {
	// Refuse an unencrypted LAN bind before anything is started, so the user
	// gets the answer instead of a daemon and a half-open port.
	if err := checkTransportSecurity(os.Stderr); err != nil {
		return err
	}

	// Refuse an unauthenticated LAN bind for the same reason: TLS says who
	// can read the screen, not who can type into it. Without --pam-auth a
	// reachable port is a shell as this account, and the SSH server refuses
	// this exact configuration on purpose.
	if err := checkAuthenticationRequirement(os.Stderr); err != nil {
		return err
	}

	// Settle the keypair here too, for the same reason: generating it can
	// fail, and a failure should not leave a daemon running behind it.
	tlsCert, tlsKey, err := resolveTLSFiles(os.Stderr)
	if err != nil {
		return err
	}

	// CRITICAL: Force lipgloss to use TrueColor BEFORE any styles are created.
	// By default, lipgloss detects color profile from os.Stdout, which isn't a TTY
	// when running as a web server. This causes all colors to be stripped.
	lipgloss.Writer.Profile = colorprofile.TrueColor

	// Set terminal environment variables
	_ = os.Setenv("TERM", "xterm-256color")
	_ = os.Setenv("COLORTERM", "truecolor")

	if debugMode {
		_ = os.Setenv("TUIOS_DEBUG_INTERNAL", "1")
	}

	// Store server config for handler
	webServerConfig.defaultSession = defaultSession
	webServerConfig.ephemeral = ephemeralMode
	webServerConfig.version = version

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-c
		log.Println("Shutting down...")
		cancel()
		// Stop in-process daemon if we started one
		session.StopInProcessDaemon()

		// Force exit after short timeout or on second signal. os.Exit skips
		// the deferred cleanup, so the spilled font goes first.
		go func() {
			select {
			case <-c:
			case <-time.After(1 * time.Second):
			}
			removeSpilledFonts()
			os.Exit(0)
		}()
	}()

	// Advertise kitty graphics support to child processes. tuios-web runs
	// atop sip+xterm.js with xterm-addon-image (kittySupport=true), so the
	// host terminal understands kitty graphics. Apps like `kitten icat` and
	// `yazi` refuse to emit graphics unless TERM looks kitty-aware, so we
	// override TERM/TERM_PROGRAM here. This is per-process and affects all
	// web sessions spawned by this tuios-web instance. getTerminalEnv() in
	// internal/terminal caches on first call via sync.Once, so we must set
	// this BEFORE any window is created.
	_ = os.Setenv("TERM", "xterm-kitty")
	_ = os.Setenv("COLORTERM", "truecolor")
	_ = os.Setenv("TERM_PROGRAM", "tuios-web")

	// Loaded once here (rather than left to each session) because the
	// appearance globals and the touch key bar are both server-wide. A bad
	// default-location config just falls back to defaults (as native tuios
	// does), but an explicit --config path failing to load is a hard error:
	// silently falling back would hide a typo the user would never see.
	userConfig, err := loadWebUserConfig()
	if err != nil {
		if webConfigPath != "" {
			return fmt.Errorf("--config %s: %w", webConfigPath, err)
		}
		userConfig = config.DefaultConfig()
	}

	// tuios-web's own default theme, distinct from native tuios's "no theme"
	// default: a trainee opening the page cold should already get a legible
	// palette/font instead of raw terminal colors. Only applies when neither
	// --theme nor config.toml's [appearance] theme said otherwise - both
	// still win, same precedence config.ApplyOverrides applies below.
	if themeName == "" && userConfig.Appearance.Theme == "" {
		themeName = "trainee"
	}

	// Appearance globals are the baseline; CLI flags win. This must run before
	// ApplyOverrides. Without it, config.toml's [appearance] section (clock,
	// sidebar, dock, scrollbar, cursor blink, leader key, etc.) never reaches
	// the globals the render loop reads, no matter what is in the file.
	config.ApplyAppearanceConfig(userConfig)

	webOverrides = config.Overrides{
		ASCIIOnly:         asciiOnly,
		BorderStyle:       borderStyle,
		DockbarPosition:   dockbarPosition,
		HideWindowButtons: hideWindowButtons,
		ScrollbackLines:   scrollbackLines,
		NoAnimations:      noAnimations,
		ThemeName:         themeName,
	}
	config.ApplyOverrides(webOverrides, userConfig)

	// If using daemon mode, ensure daemon is running. This waits for the config
	// above so a daemon started in-process reads its [daemon] table.
	if !ephemeralMode {
		if err := session.EnsureDaemonRunning(userConfig); err != nil {
			log.Printf("Warning: Failed to start daemon, falling back to ephemeral mode: %v", err)
			webServerConfig.ephemeral = true
		}
	}

	// In --pam-auth or --web-settings mode, sip's own server binds
	// loopback-only and plain HTTP; the front door (below, after
	// sip.NewServer) is what actually listens on the address the user asked
	// for and terminates TLS. Neither feature has a hook into sip itself to
	// do its job otherwise - PAM needs to gate the page-load route with a
	// dynamic per-trainee check sip's own single-fixed-password checkAuth
	// can't do (see pamauth.go), and --web-settings needs to inject markup
	// into a page embedded into the sip module at build time (see
	// websettings.go).
	needsFrontDoor := webPAMAuth || webWebSettings
	sipHost, sipPort := webHost, webPort
	sipTLSCert, sipTLSKey := tlsCert, tlsKey
	var frontInternalAddr string
	if needsFrontDoor {
		internalPort, err := probeLoopbackPort()
		if err != nil {
			return fmt.Errorf("finding an internal port for sip: %w", err)
		}
		sipHost, sipPort = "127.0.0.1", internalPort
		sipTLSCert, sipTLSKey = "", ""
		frontInternalAddr = net.JoinHostPort(sipHost, sipPort)
	}

	// Create sip server
	sipConfig := sip.DefaultConfig()
	sipConfig.Host = sipHost
	sipConfig.Port = sipPort
	sipConfig.ReadOnly = webReadOnly
	sipConfig.MaxConnections = webMaxConnections
	sipConfig.Debug = debugMode
	sipConfig.TLSCert = sipTLSCert
	sipConfig.TLSKey = sipTLSKey
	sipConfig.AllowInsecureNoTLS = webInsecure || needsFrontDoor
	if webFontPath != "" {
		if _, err := os.Stat(webFontPath); err != nil {
			return fmt.Errorf("--font-path %s: %w", webFontPath, err)
		}
	}
	fontFamily, fontPath, err := resolveFontConfig(webFontFamily, webFontPath)
	if err != nil {
		return err
	}
	defer removeSpilledFonts()
	sipConfig.FontFamily = fontFamily
	sipConfig.FontPath = fontPath

	// The touch key bar's keys are user settings, read from the same config
	// loaded above.
	leader := config.LeaderKey
	if userConfig.Keybindings.LeaderKey != "" {
		leader = userConfig.Keybindings.LeaderKey
	}
	sipConfig.MobilePrefix, sipConfig.MobileRows = mobileBar(config.NewKeybindRegistry(userConfig), leader)

	// Whether the far end is a finger is decided once, at the handshake, and
	// carried into the session on its context. See touch.go for why the
	// handshake is the only place left to ask.
	touch, ok := parseTouchMode(webTouch)
	if !ok {
		return fmt.Errorf("--touch is %q: it takes auto, on or off", webTouch)
	}
	sipConfig.ConnectMiddleware = append(sipConfig.ConnectMiddleware, touchMiddleware(touch))
	if webPAMAuth {
		sipConfig.ConnectMiddleware = append(sipConfig.ConnectMiddleware, pamAuthMiddleware(webPAMSocket, userConfig.Classroom))
		log.Printf("PAM auth enabled (service defined by the pam-helper's own /etc/pam.d/tuios-web, socket %s)", webPAMSocket)
	}
	if webWebSettings {
		sipConfig.ConnectMiddleware = append(sipConfig.ConnectMiddleware, sessionIDMiddleware())
	}

	server := sip.NewServer(sipConfig)

	// Log startup mode
	mode := "daemon"
	if webServerConfig.ephemeral {
		mode = "ephemeral"
	}
	log.Printf("Starting web server on %s (mode: %s)", serverURL(), mode)
	if webInsecure && !isLoopbackHost(webHost) {
		log.Printf("Insecure: %s is served over plain HTTP, so anyone on this network can read what you type", serverURL())
	}

	if !needsFrontDoor {
		// Serve TUIOS using sip
		return server.ServeWithProgram(ctx, createTUIOSProgramHandler())
	}

	// sip serves loopback-only (above); the front door is what actually
	// listens on the address the user asked for. It owns TLS termination
	// too, since sip's internal instance is plain HTTP.
	var frontTLS *tls.Config
	if tlsCert != "" {
		cert, err := tls.LoadX509KeyPair(tlsCert, tlsKey)
		if err != nil {
			return fmt.Errorf("loading TLS keypair for the front door: %w", err)
		}
		frontTLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	}
	pamSocket := ""
	if webPAMAuth {
		pamSocket = webPAMSocket
	}
	front := newFrontDoor(net.JoinHostPort(webHost, webPort), frontInternalAddr, frontTLS, pamSocket, webWebSettings)

	errCh := make(chan error, 2)
	go func() { errCh <- server.ServeWithProgram(ctx, createTUIOSProgramHandler()) }()
	go func() {
		var err error
		if frontTLS != nil {
			err = front.ListenAndServeTLS("", "")
		} else {
			err = front.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("PAM front door: %w", err)
		}
	}()
	go func() {
		<-ctx.Done()
		_ = front.Close()
	}()

	return <-errCh
}

// probeLoopbackPort asks the kernel for a free port on 127.0.0.1 by binding
// to port 0, reading back what it chose, and releasing it immediately. Used
// to pick sip's internal, loopback-only address whenever the front door is
// active (--pam-auth or --web-settings) without risking a fixed port
// colliding with something else on the machine.
func probeLoopbackPort() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer func() { _ = ln.Close() }()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	return port, err
}

// isLoopbackHost reports whether a bind address keeps traffic inside this
// machine. It mirrors the check sip makes when it decides whether TLS is
// mandatory, and the SSH server's own check, so all three agree on which
// binds need a certificate and which need authentication. An empty host
// binds on every interface, so it is treated as a network bind, the way
// internal/server's isLoopbackHost treats it.
func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// resolveTLSFiles decides which keypair the server serves from, generating
// sip's managed one when --auto-tls asked for it and there is none, or the one
// on disk has expired or stopped covering the address being bound.
//
// An explicit --cert wins: sip's own resolveAutoTLS defers to a configured
// keypair, and deferring the same way here keeps the two from disagreeing
// about which certificate is in use.
func resolveTLSFiles(w io.Writer) (certFile, keyFile string, err error) {
	if !webAutoTLS || webTLSCert != "" {
		return webTLSCert, webTLSKey, nil
	}
	cert, created, err := sip.EnsureManagedCert(sip.CertOptions{
		Dir:      webCertDir,
		Hosts:    webCertHosts,
		BindHost: webHost,
		Validity: certValidity(),
	})
	if err != nil {
		return "", "", fmt.Errorf("auto TLS: %w", err)
	}
	// Said before the browser says it. An unexplained "Your connection is not
	// private" on a tool that just reported success reads as the tool being
	// broken, and the next move is usually --insecure forever.
	if created {
		fmt.Fprintf(w, "\nGenerated a TLS certificate: %s\n\n%s\n\n", cert.CertFile, sip.SelfSignedWarning)
	}
	return cert.CertFile, cert.KeyFile, nil
}

// serverURL is the address to open, so a startup line can be pasted or
// tapped rather than assembled by the reader. A wildcard bind answers on
// every address this machine has, and localhost is the one that always
// works from here.
func serverURL() string {
	scheme := "http"
	if webTLSCert != "" || webAutoTLS {
		scheme = "https"
	}
	host := webHost
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}
	if host == "" {
		host = "localhost"
	}
	return fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(host, webPort))
}

// checkTransportSecurity stops a bind that would carry keystrokes in clear
// text over a network, and answers with the commands that fix it.
//
// sip enforces the same rule, but it states the escape hatch as
// AllowInsecureNoTLS, a Go field of its config that nobody holding this
// binary can reach. Deciding here means the message can name the flags this
// command actually has, filled in with the address the user typed.
//
// Nothing here asks a question first. A prompt would make the same command do
// different things depending on whether stdout is a terminal, and tuios-web is
// started by unit files at least as often as by hand. What everyone gets is
// the refusal, and the flag that answers it.
func checkTransportSecurity(w io.Writer) error {
	if (webTLSCert == "") != (webTLSKey == "") {
		// Leading with a flag name would come out capitalized by fang's
		// error rendering.
		return errors.New("pass both --cert and --key, or neither: a certificate is no use without its key")
	}
	if webTLSCert != "" || webAutoTLS || webInsecure || isLoopbackHost(webHost) {
		return nil
	}

	// Printed here rather than carried in the error: fang reflows an error
	// into a paragraph, which would run the commands together and leave
	// nothing to copy.
	fmt.Fprintf(w, `
  %s is not this machine, and without TLS every keystroke you send it, and
  everything a shell prints back, crosses the network in clear text. So pick
  how you want to reach it:

  1. Over HTTPS, from a certificate tuios-web generates and keeps.

       tuios-web --host %s --port %s --auto-tls

     It signs for itself, so every browser warns once per device and you
     accept it there. `+"`tuios-web cert info`"+` says what the warning looks
     like and how to stop seeing it.

  2. Over HTTPS, from a certificate you already have. One from your own CA,
     or a real one, never warns.

       tuios-web --host %s --port %s --cert cert.pem --key key.pem

  3. Left on this machine, reached through SSH. No certificate involved.

       ssh -L %s:localhost:%s <this-machine>

     then open http://localhost:%s at the far end.

  4. In clear text, on a network you trust and on no other.

       tuios-web --host %s --port %s --insecure

`,
		webHost,
		webHost, webPort,
		webHost, webPort,
		webPort, webPort,
		webPort,
		webHost, webPort)

	return fmt.Errorf("refusing to serve %s in clear text: pass --auto-tls, or --cert and --key, or --insecure to accept it", webHost)
}

// checkAuthenticationRequirement stops a network bind that hands every
// reachable client an unauthenticated terminal, and answers with the
// commands that fix it.
//
// TLS (checked above) protects what crosses the wire; it says nothing about
// who gets a shell. Without --pam-auth anyone who can reach the port runs a
// terminal as the account tuios-web runs under, so a loopback bind is the
// only one that ships without authentication. The SSH server refuses this
// same configuration (internal/server refuses a non-loopback bind without
// authentication); the flag --allow-unauthenticated exists for the
// deliberate exceptions, like a network reachable only from trusted
// machines.
//
// As with checkTransportSecurity, the refusal is unconditional rather than
// a prompt: tuios-web is started by unit files as often as by hand, and a
// prompt would make the same command behave differently depending on
// whether stdout is a terminal.
func checkAuthenticationRequirement(w io.Writer) error {
	if webPAMAuth || webAllowAnon || isLoopbackHost(webHost) {
		return nil
	}

	fmt.Fprintf(w, `
  %s is not this machine, and without --pam-auth everyone who reaches this
  port gets a terminal as the account tuios-web runs under: they type, a
  shell obeys. So pick one:

  1. A login per user, each running as their own Unix account.

       tuios-web --host %s --port %s --auto-tls --pam-auth

     Needs the pam-helper process running alongside; pam-helper/README.md
     walks through it.

  2. Left on this machine, reached through SSH instead of the network.

  3. An unauthenticated terminal for everyone on the network, on a network
     you trust and on no other. Combine with --read-only to keep clients
     from typing, though what every shell prints still crosses it.

       tuios-web --host %s --port %s --auto-tls --allow-unauthenticated

`,
		webHost,
		webHost, webPort,
		webHost, webPort)

	return fmt.Errorf("refusing to serve %s without authentication: pass --pam-auth, or --allow-unauthenticated to accept it", webHost)
}

// createTUIOSHandler creates a TUIOS instance for each web session.
//
// Graphics: starting with sip v0.1.12, the bundled xterm.js loads
// @xterm/addon-image 0.10.0-beta.196 with kittySupport and sixelSupport
// enabled (from xtermjs/xterm.js#5619). We force-enable the kitty/sixel
// passthroughs and route their output through the sip session's PTY slave
// so APC sequences emitted by child processes (chafa -f kitty, kitten
// icat, etc.) flow through the same pipe as bubbletea's text output and
// get rendered by the browser's image addon.
func createTUIOSHandler(sess sip.Session) (tea.Model, []tea.ProgramOption) {
	pty := sess.Pty()
	graphicsOut := sess.PtySlave()
	touch := sessionIsTouch(sess.Context())

	// A PAM-authenticated connection (--pam-auth) takes priority over both
	// the ephemeral and daemon-backed paths below, neither of which is safe
	// to hand a session that must run as a different uid per connection -
	// unless the [classroom] trainer console is enabled, in which case
	// classroom sessions are exactly a daemon-backed session whose windows
	// happen to be spawned by a held PAM login rather than tuios-web's own
	// account; see createClassroomTUIOSInstance.
	if login, ok := pamLoginFromContext(sess.Context()); ok {
		userConfig, err := loadWebUserConfig()
		if err != nil {
			userConfig = config.DefaultConfig()
		}
		if userConfig.Classroom.TrainerConsole {
			// A trainer attaching to ANOTHER trainee's session - login
			// belongs to the trainer, never the trainee, so this must go
			// through createTrainerAttachInstance, never
			// createClassroomTUIOSInstance: the latter's login-handoff
			// fallback would silently spawn the "trainee's" shells under the
			// trainer's own account if the target session didn't exist yet.
			if target, ok := classroomAttachTargetFromContext(sess.Context()); ok {
				model, opts, err := createTrainerAttachInstance(sess.Context(), login, target, pty.Width, pty.Height, graphicsOut, touch)
				if err != nil {
					log.Printf("trainer attach to %q: %v", target, err)
					return classroomErrorModel{err: err}, []tea.ProgramOption{tea.WithFPS(config.MaxFPSCap)}
				}
				return model, opts
			}

			// An authorized trainer with no specific target lands on the
			// picker instead of their own session.
			if classroomShowPickerFromContext(sess.Context()) {
				model := newClassroomPickerModel(sess.Context(), login, userConfig.Classroom.TraineePattern, pty.Width, pty.Height, graphicsOut, touch)
				return model, []tea.ProgramOption{tea.WithFPS(config.MaxFPSCap)}
			}

			// Own session (a non-trainer, or a trainer who asked for
			// ?attach=<their own username>): login and the target account
			// are the same account, so creating it via a handoff is safe.
			model, opts, err := createClassroomTUIOSInstance(sess.Context(), login, pty.Width, pty.Height, graphicsOut, touch)
			if err != nil {
				log.Printf("classroom session %q: %v", login.Username(), err)
				return classroomErrorModel{err: err}, []tea.ProgramOption{tea.WithFPS(config.MaxFPSCap)}
			}
			return model, opts
		}

		model := createPAMTUIOSInstance(login, pty.Width, pty.Height, graphicsOut, touch)
		go func() {
			<-sess.Context().Done()
			_ = login.Close()
		}()
		return model, []tea.ProgramOption{tea.WithFPS(config.MaxFPSCap)}
	}

	// Determine session name
	sessionName := webServerConfig.defaultSession

	// If ephemeral mode or daemon not available, use old behavior
	if webServerConfig.ephemeral {
		return createEphemeralTUIOSInstance(pty.Width, pty.Height, graphicsOut, touch)
	}

	// Try to connect to daemon
	model, opts, err := createDaemonTUIOSInstance(sess.Context(), sessionName, pty.Width, pty.Height, graphicsOut, touch)
	if err != nil {
		log.Printf("Warning: Failed to connect to daemon, using ephemeral mode: %v", err)
		return createEphemeralTUIOSInstance(pty.Width, pty.Height, graphicsOut, touch)
	}

	// Close the daemon client when the web session ends, otherwise the client
	// read loop, its socket, and the daemon-side connState leak per connection.
	if o, ok := model.(*app.OS); ok {
		go func() {
			<-sess.Context().Done()
			o.Cleanup()
		}()
	}

	return model, opts
}

// shortID returns the first 8 characters of an id for logging, or the whole id
// when it is shorter, so a non-UUID id cannot panic the log call.
func shortID(id string) string {
	if len(id) < 8 {
		return id
	}
	return id[:8]
}

// createEphemeralTUIOSInstance creates a standalone TUIOS instance (old behavior)
func createEphemeralTUIOSInstance(width, height int, graphicsOut *os.File, touch bool) (tea.Model, []tea.ProgramOption) {
	// Load user configuration. No identity here, so nothing the settings page
	// changes is written back.
	userConfig, saveConfig := webSessionConfigOrDefault("")

	// Set up the input handler
	app.SetInputHandler(input.HandleInput)

	// Create keybind registry
	keybindRegistry := config.NewKeybindRegistry(userConfig)

	// Create TUIOS instance with kitty/sixel graphics routed through the
	// sip PTY slave. sip v0.1.12+ bundles xterm.js's image addon with
	// kittySupport enabled, so APC sequences we forward here are rendered
	// by the browser terminal.
	tuiosInstance := app.NewOS(app.OSOptions{
		KeybindRegistry:           keybindRegistry,
		UserConfig:                userConfig,
		SaveUserConfig:            saveConfig,
		ShowKeys:                  showKeys,
		Width:                     width,
		Height:                    height,
		EnableGraphicsPassthrough: true,
		ForceGraphicsEnabled:      true,
		GraphicsOutput:            graphicsOut,
		TouchClient:               touch,
		IsWebSession:              true,
	})

	return tuiosInstance, []tea.ProgramOption{
		tea.WithFPS(config.MaxFPSCap),
	}
}

// createPAMTUIOSInstance builds a session for a connection --pam-auth already
// authenticated: an ordinary local (non-daemon) OS instance, except every
// window it creates - including the one it opens automatically here - is
// spawned by login instead of as tuios-web's own account. See OS.PAMLogin
// and AddWindow.
//
// This does not persist across a tuios-web restart the way a daemon-backed
// session does - the same limitation ephemeral mode already has, and for the
// same reason: there is no daemon process in either case for a session to
// live in independently of this one connection.
func createPAMTUIOSInstance(login *pamauth.Login, width, height int, graphicsOut *os.File, touch bool) tea.Model {
	userConfig, saveConfig := webSessionConfigOrDefault(login.Username())
	// A trainee logging in should land in a ready, typeable shell, not a
	// blank tuios screen or one sitting in window-management mode where
	// keystrokes are bindings rather than input.
	userConfig.Startup.OpenDefaultWindow = true
	userConfig.Startup.StartInTerminalMode = true

	app.SetInputHandler(input.HandleInput)
	keybindRegistry := config.NewKeybindRegistry(userConfig)

	return app.NewOS(app.OSOptions{
		KeybindRegistry:           keybindRegistry,
		UserConfig:                userConfig,
		SaveUserConfig:            saveConfig,
		ShowKeys:                  showKeys,
		Width:                     width,
		Height:                    height,
		EnableGraphicsPassthrough: true,
		ForceGraphicsEnabled:      true,
		GraphicsOutput:            graphicsOut,
		TouchClient:               touch,
		IsWebSession:              true,
		PAMLogin:                  login,
	})
}

// createDaemonTUIOSInstance creates a TUIOS instance connected to the daemon
func createDaemonTUIOSInstance(ctx context.Context, sessionName string, width, height int, graphicsOut *os.File, touch bool) (tea.Model, []tea.ProgramOption, error) {
	// Determine which session to attach to. The previous behavior  - picking
	// an arbitrary existing session  - was confusing and non-deterministic.
	// New behavior:
	//   - If --default-session is set, use that (create if missing).
	//   - Otherwise attach to a dedicated session named "web" (create if
	//     missing). Users can then `Ctrl+B S` to switch to any other session
	//     from inside TUIOS using the built-in session switcher.
	if sessionName == "" {
		sessionName = "web"
	}
	return attachDaemonSession(ctx, sessionName, true, width, height, graphicsOut, touch, "", "")
}

// attachDaemonSession connects to the daemon and attaches to sessionName,
// creating it first if createNew is true and it does not already exist, then
// builds a daemon-backed OS instance around it. Shared by the ordinary
// daemon path (createDaemonTUIOSInstance) and the classroom PAM path
// (createClassroomTUIOSInstance), which differ only in how the session comes
// to exist before this runs - createNew is always false for the latter,
// since a classroom session that does not exist yet is created via a login
// handoff, never by this attaching client.
//
// initialTitleUser is who appearance.initial_title_format's {user} expands
// to for this client's panes (classroom trainee / session owner). Empty for
// ordinary non-classroom web sessions.
//
// configOwner is the PAM username whose own settings this client reads and
// saves (see loadWebSessionConfig); empty for a connection with no identity,
// which shares the server's config and saves nothing.
func attachDaemonSession(ctx context.Context, sessionName string, createNew bool, width, height int, graphicsOut *os.File, touch bool, initialTitleUser, configOwner string) (tea.Model, []tea.ProgramOption, error) {
	// Connect to daemon
	client := session.NewTUIClient()
	v := webServerConfig.version
	if v == "" {
		v = "web-client"
	}

	// Advertise kitty graphics capability to the daemon. sip v0.1.12+
	// bundles xterm.js's image addon with kittySupport enabled, so the
	// browser terminal can render kitty APC sequences forwarded by child
	// processes. Cell dimensions are placeholders; the daemon uses them
	// for pixel-perfect sizing hints (kitty icat queries terminal cell
	// size before transmitting) and tuios-web doesn't have access to the
	// browser's real font metrics.
	webCaps := &session.ClientCapabilities{
		KittyGraphics: true,
		SixelGraphics: true,
		TerminalName:  "tuios-web",
		CellWidth:     10,
		CellHeight:    20,
	}
	if err := client.ConnectWithCapabilities(v, width, height, webCaps); err != nil {
		return nil, nil, fmt.Errorf("failed to connect to daemon: %w", err)
	}

	// Attach to session (create if doesn't exist and createNew is set).
	// webReadOnly is already enforced at the sip WebSocket layer
	// (processInput drops MsgInput before it ever reaches here); passing it
	// through too makes the daemon authoritative for this client as well,
	// the same as attach/ssh.
	state, err := client.AttachSession(sessionName, createNew, width, height, webReadOnly)
	if err != nil {
		_ = client.Close()
		return nil, nil, fmt.Errorf("failed to attach to session: %w", err)
	}

	// Start read loop for daemon messages
	client.StartReadLoop()

	// Close this daemon connection the moment the browser's own connection
	// ends, the same way the plain --pam-auth path already closes its Login
	// on sess.Context() (createTUIOSHandler, above) - a browser tab reloading
	// or closing sends no MsgDetach, and nothing else here ever notices it is
	// gone otherwise. Left unclosed, the daemon's connection for this client
	// sat open indefinitely: confirmed live as a classroom session's shared
	// terminal size staying clamped to a now-gone client's width/height
	// forever (Session.calculateEffectiveSize takes the min across every
	// still-registered client - see internal/session/daemon_size.go), which
	// no later join/leave ever re-derives back up because there was no leave
	// to derive from. ctx.Done() is sip's own per-connection lifecycle
	// signal, already relied on the same way elsewhere in this file.
	go func() {
		<-ctx.Done()
		_ = client.Close()
	}()

	// Load user configuration
	userConfig, saveConfig := webSessionConfigOrDefault(configOwner)
	keybindRegistry := config.NewKeybindRegistry(userConfig)

	// Set up the input handler
	app.SetInputHandler(input.HandleInput)

	// Create TUIOS instance connected to daemon. Graphics passthrough is
	// force-enabled and routed through the sip PTY slave so kitty/sixel
	// sequences reach the browser's xterm.js image addon (sip v0.1.12+).
	tuiosInstance := app.NewOS(app.OSOptions{
		KeybindRegistry:           keybindRegistry,
		UserConfig:                userConfig,
		SaveUserConfig:            saveConfig,
		ShowKeys:                  showKeys,
		Width:                     width,
		Height:                    height,
		IsDaemonSession:           true,
		DaemonClient:              client,
		SessionName:               sessionName,
		InitialTitleUser:          initialTitleUser,
		EnableGraphicsPassthrough: true,
		ForceGraphicsEnabled:      true,
		GraphicsOutput:            graphicsOut,
		TouchClient:               touch,
		IsWebSession:              true,
		ReadOnly:                  client.IsReadOnly(),
	})

	// Restore state from daemon if available
	if state != nil && len(state.Windows) > 0 {
		log.Printf("[WEB] Restoring %d windows from session state", len(state.Windows))
		if err := tuiosInstance.RestoreFromState(state); err != nil {
			log.Printf("Warning: Failed to restore session state: %v", err)
		}

		// Restore terminal states
		if err := tuiosInstance.RestoreTerminalStates(); err != nil {
			log.Printf("Warning: Failed to restore terminal states: %v", err)
		}

		// Set up PTY output handlers for existing windows (workspace-aware)
		// This only subscribes to PTYs for windows in the current workspace
		if err := tuiosInstance.SetupPTYOutputHandlers(); err != nil {
			log.Printf("Warning: Failed to setup PTY handlers: %v", err)
		}

		// Sync daemon PTY dimensions to match window dimensions from state
		// This fixes the issue where PTYs have stale dimensions after detach/reattach
		tuiosInstance.SyncDaemonPTYDimensions()
	}

	// Register multi-client handlers
	registerMultiClientHandlers(tuiosInstance, client)

	return tuiosInstance, []tea.ProgramOption{
		tea.WithFPS(config.MaxFPSCap),
	}, nil
}

// createClassroomTUIOSInstance builds a daemon-backed TUIOS instance for a
// PAM-authenticated connection's OWN classroom session under the
// [classroom] trainer console: login.Username()'s shells are spawned by
// login (that trainee's own Unix account) rather than tuios-web's, via the
// daemon's classroom login-handoff socket (internal/session.
// SendClassroomLogin) - not by this connection itself, so the session
// persists and stays attachable across reconnects and by an authorized
// trainer, unlike an ordinary --pam-auth session.
//
// This always uses login.Username() as the session name - never a
// caller-supplied one - because the login-handoff fallback below spawns
// shells as whoever login authenticated as. A trainer attaching to a
// DIFFERENT trainee's session must go through createTrainerAttachInstance
// instead, which never creates anything: creating a session named after one
// account but backed by another account's login would silently mislabel
// whose shells are actually running there.
//
// login is always closed by the time this returns, one way or another: it is
// either handed to the daemon (which keeps its own independent copy - see
// pamauth.Login.File) or, when the session already exists, redundant. Either
// way tuios-web has no further use for its own copy once this returns.
func createClassroomTUIOSInstance(ctx context.Context, login *pamauth.Login, width, height int, graphicsOut *os.File, touch bool) (tea.Model, []tea.ProgramOption, error) {
	defer func() { _ = login.Close() }()
	sessionName := login.Username()

	// Always hand off, even when the session may already exist - a browser
	// reconnect must not skip straight to attaching, because "already
	// exists" is not the same as "already has a live spawner": a session
	// resurrected from disk after a daemon restart exists (its windows came
	// back via RestorePTY) but was never handed a login, so it runs as the
	// daemon's own account, not this trainee's - attaching directly to it
	// would silently rejoin that wrong-account window forever. The daemon's
	// own handleClassroomHandoff already handles every shape safely: no
	// session yet - create one; a stale, spawner-less one - tear it down
	// and recreate; a live one already spawning this trainee's shells -
	// discard this login as redundant without touching it (see
	// Session.SetClassroomSpawner's own doc comment for why it never
	// replaces an in-use spawner). So this never risks killing windows
	// already open; it only costs one extra, cheap round trip to the
	// daemon on every reconnect.
	loginFD, err := login.File()
	if err != nil {
		return nil, nil, fmt.Errorf("preparing classroom login handoff: %w", err)
	}
	socketPath, err := session.GetSocketPath()
	if err != nil {
		_ = loginFD.Close()
		return nil, nil, fmt.Errorf("resolving daemon socket path: %w", err)
	}
	handoffErr := session.SendClassroomLogin(socketPath, sessionName, sessionName, loginFD, width, height)
	_ = loginFD.Close()
	if handoffErr != nil {
		return nil, nil, fmt.Errorf("creating classroom session %q (is a tuios daemon running? see docs/deployment.adoc): %w", sessionName, handoffErr)
	}

	return attachDaemonSession(ctx, sessionName, false, width, height, graphicsOut, touch, sessionName, sessionName)
}

// createTrainerAttachInstance builds a daemon-backed instance for an
// authorized trainer attaching to ANOTHER trainee's already-existing
// classroom session (see pamAuthMiddleware/classroomAttachTargetFromContext,
// which authorizes sessionName before this is ever called). login belongs to
// the trainer, not the trainee named by sessionName, so - unlike
// createClassroomTUIOSInstance's own-session path - this must never create
// the session: doing so would spawn it under the trainer's own account
// while it sits there named after the trainee, which a real trainee logging
// in later would then silently attach to instead of getting their own.
// login is only ever needed to authenticate this connection and is closed
// immediately; the target session must already be live (the trainee is
// actually logged in) or this returns an error.
func createTrainerAttachInstance(ctx context.Context, login *pamauth.Login, sessionName string, width, height int, graphicsOut *os.File, touch bool) (tea.Model, []tea.ProgramOption, error) {
	// The settings are the trainer's own, not those of the trainee whose
	// session this is.
	trainer := login.Username()
	_ = login.Close()
	model, opts, err := attachDaemonSession(ctx, sessionName, false, width, height, graphicsOut, touch, sessionName, trainer)
	if err != nil {
		return nil, nil, fmt.Errorf("trainee %q is not currently logged in (or the daemon is unreachable): %w", sessionName, err)
	}
	return model, opts, nil
}

// classroomErrorModel is a minimal full-screen error display for when a
// classroom PAM connection cannot get a working session (daemon unreachable,
// handoff rejected, etc). Shown instead of silently falling back to a
// different, non-persistent kind of session, which would be surprising for a
// feature whose entire point is a persistent, cross-attachable one.
type classroomErrorModel struct{ err error }

func (m classroomErrorModel) Init() tea.Cmd { return nil }

func (m classroomErrorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyPressMsg); ok {
		return m, tea.Quit
	}
	return m, nil
}

func (m classroomErrorModel) View() tea.View {
	var v tea.View
	v.SetContent(fmt.Sprintf("TUIOS classroom session unavailable:\n\n%v\n\nPress any key to disconnect.", m.err))
	v.AltScreen = true
	return v
}

// registerMultiClientHandlers registers handlers for multi-client messages
func registerMultiClientHandlers(m *app.OS, client *session.TUIClient) {
	// Handle state sync from other clients via channel (thread-safe)
	client.OnStateSync(func(state *session.SessionState, triggerType, sourceID string) {
		log.Printf("[WEB] Received state sync: trigger=%s, source=%s", triggerType, shortID(sourceID))
		// Send state to channel for processing in Bubble Tea event loop
		// This ensures thread-safe access to m.Windows
		if m.StateSyncChan != nil {
			select {
			case m.StateSyncChan <- state:
			default:
				log.Printf("[WEB] Warning: StateSyncChan full, dropping state sync")
			}
		}
	})

	// Handle client join notifications via channel (thread-safe)
	client.OnClientJoined(func(clientID string, clientCount int, width, height int) {
		log.Printf("[WEB] Client joined: %s (total: %d, size: %dx%d)", shortID(clientID), clientCount, width, height)
		if m.ClientEventChan != nil {
			select {
			case m.ClientEventChan <- app.ClientEvent{Type: "joined", ClientID: clientID, ClientCount: clientCount, Width: width, Height: height}:
			default:
				log.Printf("[WEB] Warning: ClientEventChan full, dropping client joined event")
			}
		}
	})

	// Handle client leave notifications via channel (thread-safe)
	client.OnClientLeft(func(clientID string, clientCount int) {
		log.Printf("[WEB] Client left: %s (remaining: %d)", shortID(clientID), clientCount)
		if m.ClientEventChan != nil {
			select {
			case m.ClientEventChan <- app.ClientEvent{Type: "left", ClientID: clientID, ClientCount: clientCount}:
			default:
				log.Printf("[WEB] Warning: ClientEventChan full, dropping client left event")
			}
		}
	})

	// Handle session resize (min of all clients). The callback runs on the daemon
	// read-loop goroutine, so the actual geometry mutation (TileAllWindows,
	// emulator resizes) must happen in Update; route it through the event channel.
	client.OnSessionResize(func(width, height, clientCount int) {
		log.Printf("[WEB] Session resize: %dx%d (clients: %d)", width, height, clientCount)
		if m.ClientEventChan != nil {
			select {
			case m.ClientEventChan <- app.ClientEvent{Type: "resize", ClientCount: clientCount, Width: width, Height: height}:
			default:
				log.Printf("[WEB] Warning: ClientEventChan full, dropping session resize event")
			}
		}
	})

	// Handle force refresh (also on the read-loop goroutine; MarkAllDirty must run
	// on the program goroutine).
	client.OnForceRefresh(func(reason string) {
		log.Printf("[WEB] Force refresh requested: %s", reason)
		if m.ClientEventChan != nil {
			select {
			case m.ClientEventChan <- app.ClientEvent{Type: "refresh", Reason: reason}:
			default:
				log.Printf("[WEB] Warning: ClientEventChan full, dropping force refresh event")
			}
		}
	})
}
