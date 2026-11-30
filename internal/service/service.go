package service

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/kardianos/service"
	"helium-drm-fixer/internal/detector"
	"helium-drm-fixer/internal/fixer"
	"helium-drm-fixer/internal/memory"
)

const (
	// ServiceName is the system identifier for the service.
	ServiceName = "HeliumDRMFixer"
	// ServiceDisplayName is the human-readable display name.
	ServiceDisplayName = "Helium Browser DRM Fixer Service"
	// ServiceDescription explains the service purpose.
	ServiceDescription = "Monitors and automatically maintains Widevine DRM components for Helium Browser."
)

// Options holds operational configuration for the background service.
type Options struct {
	InstallDir    string
	Interval      time.Duration
	HeliumPath    string
	ChromePath    string
	ForceDownload bool
	Verbose       bool
}

// program implements service.Interface for kardianos/service.
type program struct {
	service service.Service
	logger  service.Logger
	opts    Options
	stopCh  chan struct{}
}

// Start begins background monitoring when triggered by the OS service manager.
func (p *program) Start(s service.Service) error {
	p.stopCh = make(chan struct{})
	go p.run()
	return nil
}

// Stop signals the monitoring loop to terminate cleanly.
func (p *program) Stop(s service.Service) error {
	if p.stopCh != nil {
		close(p.stopCh)
	}
	return nil
}

func (p *program) run() {
	// Set memory limit soft-target to encourage prompt scavenging
	debug.SetMemoryLimit(8 * 1024 * 1024)

	if p.logger != nil {
		_ = p.logger.Infof("Helium DRM Fixer service started (check interval: %v)", p.opts.Interval)
	}

	// Initial check on service launch
	p.checkAndFix()
	memory.Trim()

	ticker := time.NewTicker(p.opts.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-p.stopCh:
			if p.logger != nil {
				_ = p.logger.Info("Helium DRM Fixer service stopped")
			}
			return
		case <-ticker.C:
			p.checkAndFix()
			memory.Trim()
		}
	}
}

func (p *program) checkAndFix() {
	fixOpts := fixer.Options{
		Verbose:       p.opts.Verbose,
		ChromePath:    p.opts.ChromePath,
		HeliumPath:    p.opts.HeliumPath,
		ForceDownload: p.opts.ForceDownload,
	}

	needed, reason, err := fixer.IsFixNeeded(fixOpts)
	if err != nil {
		if p.logger != nil {
			_ = p.logger.Warningf("DRM check warning: %v", err)
		}
		return
	}

	if !needed {
		// Helium already has Widevine in its active version folder
		return
	}

	if p.logger != nil {
		_ = p.logger.Infof("DRM fix needed (%s). Applying fix...", reason)
	}

	if err := fixer.Run(fixOpts); err != nil {
		if p.logger != nil {
			_ = p.logger.Errorf("DRM fix failed: %v", err)
			if hint := fixer.PermissionHint(err); hint != "" {
				_ = p.logger.Warning(hint)
			}
		}
	} else {
		if p.logger != nil {
			_ = p.logger.Info("DRM fix successfully applied to Helium")
		}
	}
}

func getServiceConfig(opts Options) (*service.Config, error) {
	var args []string
	args = append(args, "service", "run")
	if opts.Interval > 0 {
		args = append(args, "--interval", opts.Interval.String())
	}
	if opts.HeliumPath != "" {
		args = append(args, "--helium-path", opts.HeliumPath)
	}
	if opts.ChromePath != "" {
		args = append(args, "--chrome-path", opts.ChromePath)
	}
	if opts.ForceDownload {
		args = append(args, "--force-download")
	}
	if opts.Verbose {
		args = append(args, "--verbose")
	}

	options := service.KeyValue{
		"DelayedAutoStart":       true,
		"OnFailure":              "restart",
		"OnFailureDelayDuration": "10s",
		"OnFailureResetPeriod":   86400,
	}

	// For Linux and macOS, UserService installs in user context (~/.config/systemd/user or ~/Library/LaunchAgents)
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		options["UserService"] = true
	}

	return &service.Config{
		Name:        ServiceName,
		DisplayName: ServiceDisplayName,
		Description: ServiceDescription,
		Arguments:   args,
		Option:      options,
	}, nil
}

// IsInteractive returns true if running from a user console rather than a service manager.
func IsInteractive() bool {
	return service.Interactive()
}

// RunDaemon runs the service loop within the operating system service manager.
func RunDaemon(opts Options) error {
	if opts.Interval <= 0 {
		opts.Interval = 15 * time.Minute
	}

	svcConfig, err := getServiceConfig(opts)
	if err != nil {
		return err
	}

	prg := &program{opts: opts}
	s, err := service.New(prg, svcConfig)
	if err != nil {
		return fmt.Errorf("failed to initialize service: %w", err)
	}

	logger, err := s.Logger(nil)
	if err == nil {
		prg.logger = logger
	}
	prg.service = s

	return s.Run()
}

// Install copies the executable to a permanent location and registers that copy
// with the operating system service manager. It returns the installed path.
func Install(opts Options) (string, error) {
	installed, err := IsInstalled()
	if err != nil {
		return "", err
	}
	if installed {
		return "", errors.New("service already installed; run 'service uninstall' before reinstalling (this stops the old service)")
	}

	source, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("could not locate the current executable: %w", err)
	}

	if opts.Interval <= 0 {
		opts.Interval = 15 * time.Minute
	}

	// If HeliumPath is not provided, detect and save it now while running in the user session
	if opts.HeliumPath == "" {
		dummyLog := fixer.NewLogger(false)
		if detected, err := detector.FindHeliumBasePath(dummyLog); err == nil && detected != "" {
			opts.HeliumPath = detected
		}
	}

	return installFrom(opts, source, func(config *service.Config) error {
		s, err := service.New(&program{opts: opts}, config)
		if err != nil {
			return fmt.Errorf("failed to configure service: %w", err)
		}
		return s.Install()
	})
}

// Uninstall unregisters and removes the service from the system.
func Uninstall() error {
	s, err := newSystemService()
	if err != nil {
		return err
	}

	// Try stopping first if running
	_ = s.Stop()

	if err := s.Uninstall(); err != nil {
		return fmt.Errorf("failed to uninstall service: %w", err)
	}

	return nil
}

// ErrUnsupported is returned when the operating system has no supported service
// manager, so there is no service to manage.
var ErrUnsupported = errors.New("no supported service manager found")

// newSystemService builds a service handle for management calls (start, stop,
// status...). Management calls address the service by name; the executable path
// is only relevant for install operations.
func newSystemService() (service.Service, error) {
	svcConfig, err := getServiceConfig(Options{})
	if err != nil {
		return nil, err
	}

	s, err := service.New(&program{}, svcConfig)
	if err != nil {
		if errors.Is(err, service.ErrNoServiceSystemDetected) {
			return nil, ErrUnsupported
		}
		return nil, fmt.Errorf("failed to configure service: %w", err)
	}

	return s, nil
}

// IsInstalled reports whether the service is currently registered with the OS.
func IsInstalled() (bool, error) {
	s, err := newSystemService()
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			return false, nil
		}
		return false, err
	}

	if _, err := s.Status(); err != nil {
		if errors.Is(err, service.ErrNotInstalled) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// IsRunning reports whether the installed service is currently running.
func IsRunning() (bool, error) {
	s, err := newSystemService()
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			return false, nil
		}
		return false, err
	}

	status, err := s.Status()
	if err != nil {
		if errors.Is(err, service.ErrNotInstalled) {
			return false, nil
		}
		return false, err
	}

	return status == service.StatusRunning, nil
}

// Start instructs the OS service manager to start the installed service.
func Start() error {
	s, err := newSystemService()
	if err != nil {
		return err
	}

	if err := s.Start(); err != nil {
		return fmt.Errorf("failed to start service: %w", err)
	}

	return nil
}

// Stop instructs the OS service manager to stop the service.
func Stop() error {
	s, err := newSystemService()
	if err != nil {
		return err
	}

	if err := s.Stop(); err != nil {
		return fmt.Errorf("failed to stop service: %w", err)
	}

	return nil
}

// Restart restarts the service.
func Restart() error {
	s, err := newSystemService()
	if err != nil {
		return err
	}

	if err := s.Restart(); err != nil {
		return fmt.Errorf("failed to restart service: %w", err)
	}

	return nil
}

// Status queries the OS service manager for the current service status.
func Status() (string, error) {
	s, err := newSystemService()
	if err != nil {
		return "", err
	}

	status, err := s.Status()
	if err != nil {
		return "Not installed / Unknown", nil
	}

	switch status {
	case service.StatusRunning:
		return "Running", nil
	case service.StatusStopped:
		return "Stopped", nil
	default:
		return "Unknown / Not installed", nil
	}
}
