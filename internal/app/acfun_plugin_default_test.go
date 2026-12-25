// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"
	"testing"

	"douyin/internal/plugin"
)

// AcFun ships only as the preinstalled TS plugin: there is no built-in
// modeAcfun, the plugin sits in the 插件 group, and 视频社区 keeps Bilibili and
// YouTube.
func TestAcFunOnlyShipsAsPreinstalledPlugin(t *testing.T) {
	t.Parallel()
	reg, err := plugin.NewRegistry(plugin.RegistryOptions{PluginsDir: t.TempDir()})
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	defer reg.Close()
	if _, ok := reg.Manifest("acfun"); !ok {
		t.Fatal("acfun plugin should be preinstalled by the registry")
	}

	a := newBrowserChromeTestApp()
	a.pluginReg = reg
	a.modes = parseModeLayoutWithRegistry(nil, nil, reg)

	groups := map[modeGroupID][]appMode{}
	for _, g := range a.visibleModeGroups() {
		groups[g.id] = g.modes
	}
	if got, want := groups[modeGroupVideo], []appMode{modeBili, modeYouTube}; !slices.Equal(got, want) {
		t.Fatalf("video group = %v, want %v", got, want)
	}
	if !slices.Contains(groups[modeGroupPlugin], pluginMode("acfun")) {
		t.Fatalf("plugin group = %v, want acfun plugin", groups[modeGroupPlugin])
	}
	if gid := modeGroupOf(pluginMode("acfun")); gid != modeGroupPlugin {
		t.Fatalf("modeGroupOf(acfun plugin) = %v, want modeGroupPlugin", gid)
	}
	for _, alias := range []string{"acfun", "myacfun", "a站", "ac"} {
		if m := parseModeWith(alias, reg); m != pluginMode("acfun") {
			t.Fatalf("parseModeWith(%q) = %v, want acfun plugin", alias, m)
		}
	}
}
