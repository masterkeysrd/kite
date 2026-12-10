package gfx

import (
	"context"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

func TestAppConfigHostConfig(t *testing.T) {
	cfg := AppConfig{
		Renderer:    RendererConfig{Driver: GPUDriverVulkan, Rasterizer: RasterizerGo},
		Diagnostics: DiagnosticsConfig{GPUValidation: ToggleOn, Profiler: ToggleOff, Debug: ToggleOn},
		Linux:       LinuxAppConfig{DisplayBackend: LinuxBackendX11, WaylandDecoration: LinuxDecorSSD},
	}.hostConfig()
	if cfg.Renderer.Driver != GPUDriverVulkan || cfg.Renderer.Rasterizer != RasterizerGo ||
		cfg.Diagnostics.GPUValidation != ToggleOn || cfg.Diagnostics.Profiler != ToggleOff || cfg.Diagnostics.Debug != ToggleOn ||
		cfg.Linux.DisplayBackend != LinuxBackendX11 || cfg.Linux.WaylandDecoration != LinuxDecorSSD {
		t.Errorf("hostConfig = %+v", cfg)
	}
}

func TestNewAppResolvedConfigRecordsSources(t *testing.T) {
	app := NewApp(AppConfig{Renderer: RendererConfig{Rasterizer: RasterizerGo}})
	t.Cleanup(func() { applyRasterizer(RasterizerAuto) })
	r := app.ResolvedConfig()
	if r.Rasterizer.Value != RasterizerGo || r.Rasterizer.Source != host.SourceOption {
		t.Errorf("Rasterizer = %+v, want go from option", r.Rasterizer)
	}
}

func TestNewAppInvalidExplicitSettingFailsRun(t *testing.T) {
	app := NewApp(AppConfig{Renderer: RendererConfig{Driver: GPUDriver(99)}})
	err := app.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Renderer.Driver") {
		t.Fatalf("Run error = %v, want Renderer.Driver validation failure", err)
	}
	if app.ResolvedConfig().Driver.Source != host.SourceAuto {
		t.Error("ResolvedConfig must stay usable after a failed Open")
	}
}
