package main

import (
	"embed"
	"image"
	_ "image/png" // registers the PNG decoder for the embedded icons.

	"github.com/masterkeysrd/kite/core/tray"
)

//go:embed icons/*.png
var iconFiles embed.FS

// Icons are decoded once so their pointer identity is stable across renders;
// declarative hooks like gfx.UseTrayIcon only push OS updates on a real change.
var (
	trayIcons = map[trayBadgeState]tray.Icon{
		badgeIdle:   {Image: loadIcon("tray-idle"), Template: true},
		badgeActive: {Image: loadIcon("tray-active")},
		badgeAlert:  {Image: loadIcon("tray-alert")},
	}

	trayPreviewLight = map[trayBadgeState]image.Image{
		badgeIdle:   loadIcon("tray-preview-idle-light"),
		badgeActive: trayIcons[badgeActive].Image,
		badgeAlert:  trayIcons[badgeAlert].Image,
	}

	trayPreviewDark = map[trayBadgeState]image.Image{
		badgeIdle:   loadIcon("tray-preview-idle-dark"),
		badgeActive: trayIcons[badgeActive].Image,
		badgeAlert:  trayIcons[badgeAlert].Image,
	}

	actionIcons = map[string]image.Image{
		"kite":    loadIcon("action-kite"),
		"refresh": loadIcon("action-refresh"),
		"layers":  loadIcon("action-layers"),
		"badge":   loadIcon("action-badge"),
		"panel":   loadIcon("action-panel"),
		"bolt":    loadIcon("action-bolt"),
	}
)

func trayIconFor(state trayBadgeState) tray.Icon {
	if ic, ok := trayIcons[state]; ok {
		return ic
	}

	return trayIcons[badgeIdle]
}

func previewTrayIconFor(state trayBadgeState, dark bool) image.Image {
	icons := trayPreviewLight
	if dark {
		icons = trayPreviewDark
	}
	if img, ok := icons[state]; ok {
		return img
	}

	return icons[badgeIdle]
}

func loadIcon(name string) image.Image {
	f, err := iconFiles.Open("icons/" + name + ".png")
	if err != nil {
		panic(err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		panic(err)
	}

	return img
}
