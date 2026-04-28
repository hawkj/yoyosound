package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// ReadOnlyEntry is selectable/copyable like Entry but blocks all edits.
// We avoid Entry.Disable() because disabled state renders very light text.
type ReadOnlyEntry struct {
	*widget.Entry
}

func NewReadOnlyEntry(multiline bool) *ReadOnlyEntry {
	var e *widget.Entry
	if multiline {
		e = widget.NewMultiLineEntry()
		e.Wrapping = fyne.TextWrapWord
	} else {
		e = widget.NewEntry()
	}
	return &ReadOnlyEntry{Entry: e}
}

func (r *ReadOnlyEntry) TypedRune(_ rune) {}
func (r *ReadOnlyEntry) TypedKey(_ *fyne.KeyEvent) {}
func (r *ReadOnlyEntry) TypedShortcut(_ fyne.Shortcut) {}

