package topomap

// Key handles a key on the Map tab: s switches the source, ↑/↓ scroll.
func (tab Tab) Key(key string) Tab {
	switch key {
	case "s":
		tab.showProcessed = !tab.showProcessed
	case "up", "k":
		tab.scroll = max(0, tab.scroll-1)
	case "down", "j":
		tab.scroll++
	}

	return tab
}
