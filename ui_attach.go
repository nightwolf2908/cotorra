// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/nightwolf2908/cotorra/config"
	"github.com/nightwolf2908/cotorra/messages"
	"github.com/rivo/tview"
)

func attachmentLabel(name string) string {
	return tview.Escape(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '�'
		}
		return r
	}, name))
}

type attachmentPicker struct {
	chat    messages.Chat
	dir     string
	entries []os.DirEntry
	search  *tview.InputField
	list    *tview.List
	panel   *tview.Flex
	status  *tview.TextView
}

// cancelFileSearch stops the pending or running search; UI goroutine only.
var cancelFileSearch context.CancelFunc

func stopFileSearch() {
	if cancelFileSearch != nil {
		cancelFileSearch()
		cancelFileSearch = nil
	}
}

func openAttachmentPicker() {
	if overlayOpen() {
		return
	}
	chat := ctx.CurrentReceiver
	if chat.Id == "" || chat.Id == messages.STATUSSUFFIX {
		PrintText("Open a chat to attach a file.")
		return
	}
	if ctx.pasteInProgress || ctx.pastedImage != nil {
		PrintText("Finish or discard the clipboard paste first.")
		return
	}
	p := &attachmentPicker{
		chat:   chat,
		search: tview.NewInputField().SetLabel("Search: "),
		list:   tview.NewList().ShowSecondaryText(false),
		status: tview.NewTextView(),
	}
	focus := func(widget tview.Primitive) { ctx.App.SetFocus(widget) }
	cancel := tview.NewButton("Cancel (Esc)").SetSelectedFunc(closeOverlay)
	p.panel = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.search, 1, 0, true).AddItem(p.list, 0, 1, false).
		AddItem(p.status, 1, 0, false).AddItem(cancel, 1, 0, false)
	p.panel.SetBorder(true)
	p.search.SetChangedFunc(p.filter)
	p.search.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Key() {
		case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn, tcell.KeyEnter:
			if p.list.GetItemCount() > 0 {
				p.list.InputHandler()(ev, focus)
			}
			return nil
		}
		return ev
	})
	p.list.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Key() {
		case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2:
			ctx.App.SetFocus(p.search)
			p.search.InputHandler()(ev, focus)
			return nil
		}
		return ev
	})
	if !p.openDir(config.Config.General.DownloadPath) && !p.openDir(config.GetHomeDir()) && !p.openDir(".") {
		PrintText("Could not open a starting folder.")
		return
	}
	overlayFocus = ctx.TextInput
	overlayName = "attach"
	pages.AddAndSwitchToPage("attach", p.panel, true)
	ctx.App.SetFocus(p.search)
}

func (p *attachmentPicker) openDir(path string) bool {
	dir, err := filepath.Abs(path)
	if err == nil {
		var entries []os.DirEntry
		entries, err = os.ReadDir(dir)
		if err == nil {
			p.dir, p.entries = dir, entries
			p.panel.SetTitle(" Attach file | " + attachmentLabel(dir) + " ")
			if p.search.GetText() == "" {
				p.filter("")
			} else {
				p.search.SetText("")
			}
			return true
		}
	}
	p.status.SetText(fmt.Sprintf("Cannot open folder: %v", err))
	return false
}

// filter lists the matches in the open folder at once, then searches the whole
// system.
func (p *attachmentPicker) filter(query string) {
	stopFileSearch()
	text := strings.TrimSpace(query)
	p.list.Clear()
	parent := filepath.Dir(p.dir)
	if query == "" && parent != p.dir {
		p.list.AddItem("../", "", 0, func() { p.openDir(parent) })
	}
	query = strings.ToLower(query)
	for _, entry := range p.entries {
		if !strings.Contains(strings.ToLower(entry.Name()), query) {
			continue
		}
		path := filepath.Join(p.dir, entry.Name())
		name := attachmentLabel(entry.Name())
		if entry.IsDir() {
			p.list.AddItem(name+"/", "", 0, func() { p.openDir(path) })
		} else if entry.Type().IsRegular() {
			p.list.AddItem(name, "", 0, func() { p.confirm(path) })
		}
	}
	if utf8.RuneCountInString(text) >= fileSearchMin {
		p.status.SetText("Searching the whole system...")
		p.searchSystem(text)
		return
	}
	hint := "Type to search the whole system   ↑/↓ to select   Enter to open"
	if p.list.GetItemCount() == 0 {
		hint = "No matching files or folders here; keep typing to search the whole system"
	}
	p.status.SetText(hint)
}

// searchSystem runs fd once typing pauses and adds its results to the list.
// UI goroutine only; the search itself runs in its own goroutine.
func (p *attachmentPicker) searchSystem(query string) {
	search, cancel := context.WithCancel(context.Background())
	cancelFileSearch = cancel
	app, dir := ctx.App, p.dir
	go func() {
		select {
		case <-search.Done():
			return
		case <-time.After(fileSearchDelay):
		}
		files, more, err := searchFiles(search, query, dir, config.GetHomeDir())
		if search.Err() != nil {
			return
		}
		app.QueueUpdateDraw(func() {
			if search.Err() == nil { // still the current query
				p.addFound(files, more, err)
			}
		})
	}()
}

// addFound appends search results below the matches of the open folder.
func (p *attachmentPicker) addFound(files []foundFile, more bool, err error) {
	home := config.GetHomeDir()
	for _, f := range files {
		name, folder := attachmentLabel(filepath.Base(f.path)), attachmentLabel(shortPath(filepath.Dir(f.path), home))
		open := func() { p.confirm(f.path) }
		if f.isDir {
			name += "/"
			open = func() { p.openDir(f.path) }
		}
		p.list.AddItem(name+"  [::d]"+folder+"[::-]", "", 0, open)
	}
	count := p.list.GetItemCount()
	switch {
	case errors.Is(err, errNoFd):
		p.status.SetText("Only this folder was searched: install fd to search the whole system")
	case errors.Is(err, context.DeadlineExceeded):
		p.status.SetText(fmt.Sprintf("%d found; the search took too long and was stopped", count))
	case err != nil:
		p.status.SetText("Search failed: " + attachmentLabel(err.Error()))
	case count == 0:
		p.status.SetText("No matching files or folders")
	case more:
		p.status.SetText(fmt.Sprintf("Best %d matches; type more to narrow the search", count))
	default:
		p.status.SetText(fmt.Sprintf("%d found   ↑/↓ to select   Enter to open", count))
	}
}

func (p *attachmentPicker) confirm(path string) {
	stopFileSearch()
	name := p.chat.Name
	if name == "" {
		name = p.chat.Id
	}
	modal := tview.NewModal().SetText(attachmentLabel(filepath.Base(path)) + " → " + attachmentLabel(name) +
		"\n\n" + attachmentLabel(shortPath(filepath.Dir(path), config.GetHomeDir()))).
		AddButtons([]string{"Send", "Cancel"}).
		SetDoneFunc(func(index int, _ string) {
			closeOverlay()
			if index != 0 {
				return
			}
			if ctx.CurrentReceiver.Id != p.chat.Id {
				PrintText("Attachment cancelled because the chat changed.")
				return
			}
			ctx.SessionManager.SendAttachment(p.chat.Id, path)
		})
	pages.AddPage("attach", modal, true, true)
	ctx.App.SetFocus(modal)
}
