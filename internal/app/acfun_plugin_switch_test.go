// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"
	"testing"

	"douyin/internal/plugin"
)

// The AcFun TS plugin coexists with the built-in modeAcfun: the built-in keeps
// its place in 视频社区 alongside Bilibili and YouTube, the plugin sits in the
// 插件 group, and "acfun" aliases keep resolving to the built-in mode.
func TestAcFunPluginCoexistsWithBuiltIn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	reg, err := plugin.NewRegistry(plugin.RegistryOptions{PluginsDir: dir})
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	defer reg.Close()
	if _, ok := reg.Manifest("myacfun"); !ok {
		t.Fatal("myacfun plugin should be preinstalled by the registry")
	}
	a := newBrowserChromeTestApp()
	a.pluginReg = reg
	a.modes = parseModeLayoutWithRegistry(nil, nil, reg)

	groups := map[modeGroupID][]appMode{}
	for _, g := range a.visibleModeGroups() {
		groups[g.id] = g.modes
	}
	if got, want := groups[modeGroupVideo], []appMode{modeBili, modeYouTube, modeAcfun}; !slices.Equal(got, want) {
		t.Fatalf("video group = %v, want %v", got, want)
	}
	if !slices.Contains(groups[modeGroupPlugin], pluginMode("myacfun")) {
		t.Fatalf("plugin group = %v, want myacfun plugin", groups[modeGroupPlugin])
	}
	avail := a.modes.availableModes()
	if !slices.Contains(avail, modeAcfun) {
		t.Fatalf("available modes = %v, want built-in modeAcfun", avail)
	}
	if !slices.Contains(avail, pluginMode("myacfun")) {
		t.Fatalf("available modes = %v, want myacfun plugin", avail)
	}
	if gid := modeGroupOf(pluginMode("myacfun")); gid != modeGroupPlugin {
		t.Fatalf("modeGroupOf(myacfun plugin) = %v, want modeGroupPlugin", gid)
	}
	if m := parseModeWith("acfun", reg); m != modeAcfun {
		t.Fatalf("parseModeWith(acfun) = %v, want built-in modeAcfun", m)
	}

	if err := reg.Uninstall("myacfun"); err != nil {
		t.Fatalf("Uninstall(myacfun): %v", err)
	}
	if got := a.modes.groupModes(modeGroupVideo); !slices.Contains(got, modeAcfun) {
		t.Fatalf("video group after uninstall = %v, want built-in AcFun", got)
	}
	if m := parseModeWith("acfun", reg); m != modeAcfun {
		t.Fatalf("parseModeWith(acfun) after uninstall = %v, want built-in modeAcfun", m)
	}
}
