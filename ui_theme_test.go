// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"maps"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/nightwolf2908/cotorra/config"
	"github.com/nightwolf2908/cotorra/messages"
	"github.com/rivo/tview"
)

func restoreTheme(t *testing.T) {
	names, styles, rgb := maps.Clone(tcell.ColorNames), tview.Styles, rgbTerminal
	oldCtx, background := ctx, config.Config.Colors.Background
	t.Cleanup(func() {
		maps.Copy(tcell.ColorNames, names)
		tview.Styles, rgbTerminal, ctx = styles, rgb, oldCtx
		config.Config.Colors.Background = background
	})
}

// No drawn cell may use a colour that a terminal theme can change.
func TestThemeIgnoresTerminalPalette(t *testing.T) {
	for name, rgb := range map[string]bool{"rgb": true, "256 colours": false} {
		t.Run(name, func(t *testing.T) {
			restoreTheme(t)
			applyTheme(rgb)
			ctx = &AppContext{App: tview.NewApplication()}
			left := SetupLeftPane()
			ctx.AllChats = []*messages.Conversation{
				{JID: "1@s.whatsapp.net", Name: "Ana", Unread: 2, LastMsgTime: 1},
				{JID: "2@g.us", Name: "Family", LastMsgTime: 1},
				{JID: messages.STATUSSUFFIX, Name: "Status", LastMsgTime: 1},
			}
			RenderChatTable()
			ctx.ChatTable.Focus(func(tview.Primitive) {})
			text := tview.NewTextView().SetDynamicColors(true).SetText("[green]a[-] [blue::b]b[-::-] [::d]c[::-] [black:white]d")
			input := tview.NewInputField().SetText("/")
			setupCommandCompletion(input)
			list := tview.NewList().AddItem("one", "", 0, nil).AddItem("two  [::d]~/x[::-]", "", 0, nil)
			modal := tview.NewModal().SetText("Send?").AddButtons([]string{"Send", "Cancel"})
			root := tview.NewFlex().AddItem(left, 30, 0, true).AddItem(text, 0, 1, false).
				AddItem(input, 0, 1, false).AddItem(list, 0, 1, false).AddItem(modal, 0, 1, false)

			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			screen.SetSize(160, 30)
			root.SetRect(0, 0, 160, 30)
			fillBackground(screen)
			root.Draw(screen)
			screen.Show()
			cells, width, _ := screen.GetContents()
			for i, cell := range cells {
				fg, bg, _ := cell.Style.Decompose()
				used := []tcell.Color{bg}
				if text := string(cell.Runes); text != "" && text != " " {
					used = append(used, fg) // the text colour of a blank cell is not visible
				}
				for _, c := range used {
					if !c.IsRGB() && (rgb || !c.Valid() || c < tcell.PaletteColor(16)) {
						t.Fatalf("cell %d,%d %q uses themed colour %v on %v", i%width, i/width, string(cell.Runes), fg, bg)
					}
				}
			}
		})
	}
}

func TestConfiguredHexAndDefaultColors(t *testing.T) {
	restoreTheme(t)
	config.Config.Colors.Background = "#102030"
	applyTheme(true)
	if got := tview.Styles.PrimitiveBackgroundColor.Hex(); got != 0x102030 {
		t.Errorf("background = %06x", got)
	}
	if uiColor("default") != tcell.ColorDefault {
		t.Error("default should keep the terminal colour")
	}
}
