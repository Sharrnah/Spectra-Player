package main

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
)

const packCatalogKey = "visual-pack-library-v1"

type savedPack struct {
	Path    string `json:"path"`
	Name    string `json:"name,omitempty"`
	Effect  string `json:"effect,omitempty"`
	Exclude bool   `json:"exclude,omitempty"`

	cursor      string
	unavailable bool
}

type packCatalog struct {
	Packs []savedPack `json:"packs"`
	Mix   bool        `json:"mix"`
}

func readPackCatalog(prefs fyne.Preferences) packCatalog {
	var decoded packCatalog
	var catalog packCatalog
	if err := json.Unmarshal([]byte(prefs.String(packCatalogKey)), &decoded); err == nil {
		catalog.Mix = decoded.Mix
		for _, pack := range decoded.Packs {
			if strings.TrimSpace(pack.Path) != "" && catalog.index(pack.Path) < 0 {
				catalog.Packs = append(catalog.Packs, pack)
			}
		}
	}
	last := prefs.String("last-pack")
	if last != "" && catalog.index(last) < 0 {
		catalog.Packs = append(catalog.Packs, savedPack{Path: last, Effect: prefs.String("pack-effect")})
	}
	return catalog
}

func (c packCatalog) save(prefs fyne.Preferences) {
	if value, err := json.Marshal(c); err == nil {
		prefs.SetString(packCatalogKey, string(value))
	}
}

func packPathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func (c packCatalog) index(path string) int {
	key := packPathKey(path)
	for i, saved := range c.Packs {
		if packPathKey(saved.Path) == key {
			return i
		}
	}
	return -1
}

func (c *packCatalog) remember(path, name string) *savedPack {
	if i := c.index(path); i >= 0 {
		c.Packs[i].Name, c.Packs[i].unavailable = name, false
		return &c.Packs[i]
	}
	c.Packs = append(c.Packs, savedPack{Path: path, Name: name})
	return &c.Packs[len(c.Packs)-1]
}

func (p savedPack) displayName() string {
	if p.Name != "" {
		return p.Name
	}
	return filepath.Base(p.Path)
}

func (c packCatalog) nextSelectedPack(active string) string {
	if !c.Mix || len(c.Packs) < 2 {
		return ""
	}
	selected := 0
	for _, p := range c.Packs {
		if !p.Exclude && !p.unavailable {
			selected++
		}
	}
	if selected < 2 {
		// With one selected pack, the rotation stays there. If currently on
		// an excluded pack, enter that single selected pack on the next tick.
		if selected == 0 || c.index(active) < 0 {
			return ""
		}
		current := c.Packs[c.index(active)]
		if !current.Exclude && !current.unavailable {
			return ""
		}
	}
	start := c.index(active)
	for step := 1; step <= len(c.Packs); step++ {
		p := c.Packs[(start+step)%len(c.Packs)]
		if packPathKey(p.Path) != packPathKey(active) && !p.Exclude && !p.unavailable {
			return p.Path
		}
	}
	return ""
}
