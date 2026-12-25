// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"
	"testing"

	"douyin/internal/plugin"
)

// The AcFun TS plugin is an alternative to the built-in modeAcfun: installing
// it swaps the built-in out while keeping AcFun alongside Bilibili and YouTube
// in 视频社区; uninstalling restores the built-in mode.
func TestAcFunPluginReplacesBuiltInInVideoCommunity(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	reg, err := plugin.NewRegistry(plugin.RegistryOptions{PluginsDir: dir})
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	defer reg.Close()
	a := newBrowserChromeTestApp()
	a.pluginReg = reg
	a.modes = parseModeLayoutWithRegistry(nil, nil, reg)

	videoGroup := func() []appMode {
		for _, g := range a.visibleModeGroups() {
			if g.id == modeGroupVideo {
				return g.modes
			}
		}
		return nil
	}
	pluginGroup := func() []appMode {
		for _, g := range a.visibleModeGroups() {
			if g.id == modeGroupPlugin {
				return g.modes
			}
		}
		return nil
	}

	before := videoGroup()
	if !slices.Contains(before, modeBili) || !slices.Contains(before, modeYouTube) || !slices.Contains(before, modeAcfun) {
		t.Fatalf("before install: video group = %v, want Bili/YouTube/Acfun", before)
	}
	if slices.Contains(a.modes.availableModes(), pluginMode(acfunPluginID)) {
		t.Fatal("uninstalled AcFun plugin should not be in available modes")
	}

	bundle, ok := plugin.BuiltinBundle(acfunPluginID)
	if !ok {
		t.Fatal("BuiltinBundle(acfun) missing")
	}
	if _, err := reg.Install(bundle); err != nil {
		t.Fatalf("Install(acfun): %v", err)
	}

	want := []appMode{modeBili, modeYouTube, pluginMode(acfunPluginID)}
	if got := videoGroup(); !slices.Equal(got, want) {
		t.Fatalf("after install: video group = %v, want %v", got, want)
	}
	if slices.Contains(pluginGroup(), pluginMode(acfunPluginID)) {
		t.Fatal("AcFun plugin must not also appear in the plugin group")
	}
	if slices.Contains(a.modes.availableModes(), modeAcfun) {
		t.Fatal("built-in modeAcfun must be hidden while the plugin is installed")
	}
	if m := parseModeWith("acfun", reg); m != pluginMode(acfunPluginID) {
		t.Fatalf("parseModeWith(acfun) = %v, want plugin mode", m)
	}
	if m := parseModeWith("myacfun", reg); m != pluginMode(acfunPluginID) {
		t.Fatalf("parseModeWith(myacfun) = %v, want plugin mode", m)
	}
	if gid := modeGroupOf(pluginMode(acfunPluginID)); gid != modeGroupVideo {
		t.Fatalf("modeGroupOf(acfun plugin) = %v, want modeGroupVideo", gid)
	}

	if err := reg.Uninstall(acfunPluginID); err != nil {
		t.Fatalf("Uninstall(acfun): %v", err)
	}
	if got := videoGroup(); !slices.Contains(got, modeAcfun) || slices.Contains(got, pluginMode(acfunPluginID)) {
		t.Fatalf("after uninstall: video group = %v, want built-in AcFun restored", got)
	}
	if m := parseModeWith("acfun", reg); m != modeAcfun {
		t.Fatalf("parseModeWith(acfun) after uninstall = %v, want built-in modeAcfun", m)
	}
}
