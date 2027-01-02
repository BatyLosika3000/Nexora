package main

import "strconv"

// Bound both the raw ABI allocation and the largest PNG response, including
// requests from older clients (no requested size). This is a pixel dimension.
func remoteIconEdge(px int) int {
	if px <= 0 {
		return 96
	}
	return max(40, min(px, 160))
}

// Keep UIA result sets navigable. Each page is its own revision: only IDs on
// the currently displayed page may be acted on. Shrinking trees clamp naturally.
func (d *remoteDesk) controlPageRows(items []remoteTarget) []remoteTarget {
	const perPage = 60
	if n := len(items); n > 0 && items[n-1].Kind == "_uia_limit" {
		items = items[:n-1]
		d.status = "uia:partial"
	}
	items = d.organizeControls(items)
	pages := max(1, (len(items)+perPage-1)/perPage)
	d.controlPage = max(0, min(d.controlPage, pages-1))
	start := perPage * d.controlPage
	stop := min(len(items), start+perPage)
	rows := make([]remoteTarget, 0, stop-start+2)
	nav := func(op string, index int, prefix string) remoteTarget {
		return remoteTarget{remoteRow: remoteRow{ID: remoteID("control-page", d.window.ID, op, strconv.Itoa(d.controlPage)), Kind: "page", Name: prefix + " " + strconv.Itoa(index+1) + " / " + strconv.Itoa(pages), Actions: op}}
	}
	if start > 0 {
		rows = append(rows, nav("earlier", d.controlPage-1, "‹"))
	}
	rows = append(rows, items[start:stop]...)
	if stop < len(items) {
		rows = append(rows, nav("later", d.controlPage+1, "›"))
	}
	return rows
}
