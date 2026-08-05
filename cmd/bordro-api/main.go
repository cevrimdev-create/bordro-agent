package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/cevrim/bordro-agent/internal/api"
	"github.com/cevrim/bordro-agent/internal/release"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func main() {
	configPath := flag.String("config", "config/tr-2026.12.json", "rule config path")
	configDir := flag.String("config-dir", "", "directory containing runtime-selectable rule configs")
	address := flag.String("addr", defaultAddress(), "HTTP listen address")
	validateOnly := flag.Bool("validate-config", false, "validate config and exit")
	verifyReleaseManifest := flag.String("verify-release-manifest", "", "release manifest path to verify and exit")
	releaseManifest := flag.String("release-manifest", "", "release manifest required by the running config")
	requireReleased := flag.Bool("require-released", false, "require accounting/legal-approved released manifest status")
	flag.Parse()
	if *verifyReleaseManifest != "" {
		manifest, err := release.VerifyFile(*verifyReleaseManifest, *requireReleased)
		if err != nil {
			slog.Error("release manifest doğrulanamadı", "error", err)
			os.Exit(1)
		}
		fmt.Printf("release manifest geçerli: status=%s profile=%s version=%s sha256=%s\n", manifest.Status, manifest.Artifact.ProfileID, manifest.Artifact.RuleSetVersion, manifest.Artifact.RuleSetSHA256)
		return
	}

	config, err := rules.LoadFile(*configPath)
	if err != nil {
		slog.Error("config yüklenemedi", "error", err)
		os.Exit(1)
	}
	if *validateOnly {
		fmt.Printf("config geçerli: profile=%s version=%s\n", config.ProfileID, config.RuleSetVersion)
		return
	}
	if *releaseManifest != "" {
		manifest, err := release.VerifyFile(*releaseManifest, *requireReleased)
		if err != nil {
			slog.Error("release manifest doğrulanamadı", "error", err)
			os.Exit(1)
		}
		if manifest.Artifact.ProfileID != config.ProfileID || manifest.Artifact.RuleSetVersion != config.RuleSetVersion || manifest.Artifact.RuleSetSHA256 != config.ArtifactSHA256 {
			slog.Error("release manifest deployment config ile eşleşmiyor")
			os.Exit(1)
		}
	}

	selectedConfigDir := strings.TrimSpace(*configDir)
	if selectedConfigDir == "" {
		selectedConfigDir = filepath.Dir(*configPath)
	}
	catalog, err := loadConfigCatalog(selectedConfigDir)
	if err != nil {
		slog.Error("runtime config kataloğu yüklenemedi", "error", err)
		os.Exit(1)
	}
	configManager, err := api.NewConfigManager(config, catalog)
	if err != nil {
		slog.Error("runtime config yöneticisi oluşturulamadı", "error", err)
		os.Exit(1)
	}
	authenticator, err := api.NewAPIKeyAuthenticator(os.Getenv("BORDRO_API_KEY"))
	if err != nil {
		slog.Error("API kimlik doğrulaması yapılandırılamadı", "error", err)
		os.Exit(1)
	}
	handler := authenticator.Handler(api.NewServerWithConfigManager(configManager).Handler())
	server := api.NewHTTPServer(handler, *address)

	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("bordro API başlatıldı", "addr", *address, "profile", config.ProfileID, "rule_set_version", config.RuleSetVersion)
		serverErrors <- server.ListenAndServe()
	}()

	shutdownContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErrors:
		if err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server durdu", "error", err)
			os.Exit(1)
		}
	case <-shutdownContext.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			slog.Error("HTTP server kapatılamadı", "error", err)
			os.Exit(1)
		}
	}
}

func loadConfigCatalog(configDir string) ([]rules.Config, error) {
	info, err := os.Stat(configDir)
	if err != nil {
		return nil, fmt.Errorf("config directory %q okunamadı: %w", configDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("config directory %q bir klasör değil", configDir)
	}

	paths, err := filepath.Glob(filepath.Join(configDir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("config dosyaları listelenemedi: %w", err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("config directory %q içinde JSON config bulunamadı", configDir)
	}

	catalog := make([]rules.Config, 0, len(paths))
	for _, path := range paths {
		config, err := rules.LoadFile(path)
		if err != nil {
			return nil, fmt.Errorf("runtime config %q yüklenemedi: %w", path, err)
		}
		catalog = append(catalog, config)
	}
	return catalog, nil
}

func defaultAddress() string {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		return ":8080"
	}
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}
