// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"
)

func TestDefaults_CmdPrefix(t *testing.T) {
	if Config.General.CmdPrefix != "/" {
		t.Errorf("expected default CmdPrefix '/', got %q", Config.General.CmdPrefix)
	}
}

func TestDefaults_DownloadPath(t *testing.T) {
	if got := Config.General; got.DownloadPath != xdg.UserDirs.Download || got.PreviewPath != xdg.UserDirs.Download {
		t.Errorf("default folders = %q, %q, want %q", got.DownloadPath, got.PreviewPath, xdg.UserDirs.Download)
	}
}

func TestSystemDownloads(t *testing.T) {
	home := t.TempDir()
	old, system := filepath.Join(home, "Downloads"), filepath.Join(home, "Descargas")
	for _, tt := range []struct{ name, path, system, want string }{
		{"old default, no folder", old, system, system},
		{"trailing slash", old + "/", system, system},
		{"other folder is kept", filepath.Join(home, "media"), system, filepath.Join(home, "media")},
		{"system folder unknown", old, "", old},
	} {
		if got := systemDownloads(tt.path, home+"/", tt.system); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	if got := systemDownloads(old, home, system); got != old {
		t.Errorf("an existing ~/Downloads must be kept, got %q", got)
	}
}

func TestDefaults_KeyBindings(t *testing.T) {
	tests := []struct {
		name     string
		got      string
		expected string
	}{
		{"SwitchPanels", Config.Keymap.SwitchPanels, "Tab"},
		{"FocusInput", Config.Keymap.FocusInput, "Ctrl+Space"},
		{"CommandQuit", Config.Keymap.CommandQuit, "Ctrl+q"},
		{"CommandHelp", Config.Keymap.CommandHelp, "Ctrl+g"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, tt.got)
			}
		})
	}
}

func TestDefaults_Colors(t *testing.T) {
	if Config.Colors.Background != "black" {
		t.Errorf("expected default Background 'black', got %q", Config.Colors.Background)
	}
	if Config.Colors.Positive != "green" {
		t.Errorf("expected default Positive 'green', got %q", Config.Colors.Positive)
	}
}

func TestDefaults_Ui(t *testing.T) {
	if Config.Ui.ChatSidebarWidth != 30 {
		t.Errorf("expected default ChatSidebarWidth 30, got %d", Config.Ui.ChatSidebarWidth)
	}
}

func TestGetHomeDir(t *testing.T) {
	home := GetHomeDir()
	if home == "" {
		t.Error("GetHomeDir returned empty string")
	}
	if !strings.HasSuffix(home, string(os.PathSeparator)) {
		t.Errorf("GetHomeDir should end with path separator, got %q", home)
	}
}

func TestGetSessionFilePath(t *testing.T) {
	path := GetSessionFilePath()
	if path == "" {
		t.Error("GetSessionFilePath returned empty string")
	}
}
