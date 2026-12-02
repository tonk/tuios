package app

import (
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/tonk/tuios/internal/config"
	"github.com/tonk/tuios/internal/overlay"
	"github.com/tonk/tuios/internal/theme"
)

// workspacePillBg is the fill one pill state rests on: workspace_pill_active_bg
// or workspace_pill_inactive_bg when a theme's [ui] table sets one, and the
// same neutral Panel step every pill has always rested on otherwise.
func workspacePillBg(active bool, pal overlay.Palette) color.Color {
	if bg := theme.WorkspacePillBg(active); bg != nil {
		return bg
	}
	return pal.Panel
}

// workspacePillFg is the ink one pill state is drawn in, over workspacePillBg's
// fill: workspace_pill_active_fg/workspace_pill_inactive_fg when set, and the
// theme-derived default otherwise.
//
// The derived defaults go through theme.Readable, so the strip is legible by
// measurement rather than by whichever theme it was last looked at under. At
// rest that is FgDim: FgMute is the token for separators and disabled things
// and it put a workspace you can switch to at 2.19:1, present but not readable.
// Active is the accent, which follows the terminal theme and so cannot be
// trusted on its own; Charple alone measures 2.76:1 on Panel. An explicit
// override is trusted as the user's own final choice and skips that check,
// the same as every other override in this package.
func workspacePillFg(active bool, pal overlay.Palette) color.Color {
	bg := workspacePillBg(active, pal)
	if fg := theme.WorkspacePillFg(active); fg != nil {
		return fg
	}
	if active {
		return theme.Readable(pal.Accent, bg)
	}
	return theme.Readable(pal.FgDim, bg)
}

// dockStripArrowFg is the ink the overflow arrows are drawn in. They wear no
// fill of their own, so they are read against whatever the row's background
// actually is: dr.contrastBg, which is the row's dock_bg override when a
// theme sets one, and pal.Canvas (today's assumption about the bare canvas
// the bar sits on) otherwise. They are controls, not separators, and an
// overflow arrow nobody can see is a strip that looks like it ends.
func dockStripArrowFg(dr dockRowStyle) color.Color {
	return theme.Readable(dr.pal.FgDim, dr.contrastBg)
}

// dockRowStyle carries this frame's dock-row background decision, computed once
// per render and threaded through every function that draws a bare span
// (spacers, joiners, pill end-caps) or picks a foreground against the row's
// ground. has is false, and background/fill are no-ops, unless the active
// theme sets dock_bg - the dock paints no background at all by default, so
// nothing changes for a theme that doesn't opt in.
type dockRowStyle struct {
	pal        overlay.Palette
	bg         color.Color
	has        bool
	contrastBg color.Color
}

// currentDockRow resolves this frame's dockRowStyle from the active theme.
func currentDockRow(pal overlay.Palette) dockRowStyle {
	bg, has := theme.DockRowBackground()
	contrast := pal.Canvas
	if has {
		contrast = bg
	}
	return dockRowStyle{pal: pal, bg: bg, has: has, contrastBg: contrast}
}

// background applies dr's background to st, or returns st untouched when no
// dock_bg override is set.
func (dr dockRowStyle) background(st lipgloss.Style) lipgloss.Style {
	if !dr.has {
		return st
	}
	return st.Background(dr.bg)
}

// fill paints a bare span (a spacer or joiner with no style of its own) with
// dr's background, or returns it untouched when no override is set.
func (dr dockRowStyle) fill(s string) string {
	if !dr.has {
		return s
	}
	return lipgloss.NewStyle().Background(dr.bg).Render(s)
}

// sysInfoPart is one already-styled entry in the dock's right-hand info
// block (a CPU/RAM readout or a mode-indicator glyph). kind is
// DockIndicatorNone for the plain readouts, which have no tooltip.
type sysInfoPart struct {
	text string
	kind DockIndicatorKind
}

// joinSysInfoParts joins already-styled sysInfoParts with joiner, without
// re-styling their contents - each part carries its own color.
func joinSysInfoParts(parts []sysInfoPart, joiner string) string {
	texts := make([]string, len(parts))
	for i, p := range parts {
		texts[i] = p.text
	}
	return strings.Join(texts, joiner)
}

// indicatorSpan is one mode-indicator glyph's columns, relative to the start
// of the dock's right-hand info block. Converted to an absolute
// dockIndicatorHit once the block's own starting column is known.
type indicatorSpan struct {
	kind   DockIndicatorKind
	x0, x1 int
}

// dockIndicatorGlyph styles one mode-indicator glyph: a high-contrast color
// while its mode is on, a dull one while it is off - overridable per theme
// and per indicator (dock_indicator_mouse_active_fg,
// dock_indicator_tiling_active_fg, dock_indicator_focus_follows_mouse_active_fg,
// and their _inactive_fg twins), falling back to the generic
// dock_indicator_active_fg / dock_indicator_inactive_fg, and from there to
// pal.Success / pal.FgMute.
func (m *OS) dockIndicatorGlyph(dr dockRowStyle, glyph string, active bool, kind DockIndicatorKind) string {
	fg := dr.pal.FgMute
	if active {
		fg = dr.pal.Success
	}
	var ov color.Color
	switch kind {
	case DockIndicatorMouse:
		ov = theme.DockIndicatorMouseFg(active)
	case DockIndicatorTiling:
		ov = theme.DockIndicatorTilingFg(active)
	case DockIndicatorFocusFollowsMouse:
		ov = theme.DockIndicatorFocusFollowsMouseFg(active)
	default:
		ov = theme.DockIndicatorFg(active)
	}
	if ov != nil {
		fg = ov
	}
	// A bare glyph is a one-column hover target, which a real mouse's own
	// jitter bounces off of - the tooltip clears the instant the pointer
	// drifts a cell over, and hovering "the glyph" reads as a flicker rather
	// than a label. A cell of padding either side, the same as the dock's
	// session icons (dockSessionBody), gives the pointer room to sit still.
	return dr.background(lipgloss.NewStyle().Foreground(fg)).Render(" " + glyph + " ")
}

// workspacePill renders one workspace pill for the dock strip. Every pill rests
// on the same Panel step the minimized entries do, with a column of padding
// either side of its label: the fill is what gives it a shape, and the bare
// column between two of them is what keeps them apart.
//
// Active is the accent label, bold and underlined across the whole pill, on
// that same quiet fill. An inverse slab is the loudest mark the grammar has and
// it was being spent on the thing the user already knows; the underline says
// the same in one attribute, survives ASCII mode and monochrome (both are
// attributes, not glyphs), and leaves the mode pill as the bar's only saturated
// element. Both states measure workspacePillWidth(label), so the strip does not
// reflow as the current workspace moves along it.
//
// The label is passed in rather than derived: the tab that carries it also
// carries the width the hit rectangle was cut to, and the two must be the same
// string.
func workspacePill(label string, active bool, pal overlay.Palette, dr dockRowStyle) string {
	fill := workspacePillBg(active, pal)
	body := sidebarStyle(fill, workspacePillFg(active, pal))
	if active {
		body = body.Bold(true).Underline(config.DockPillUnderline)
	}
	// The caps take the fill's colour as their foreground, which is how a half
	// circle reads as the rounded end of the pill rather than as a glyph beside
	// it. ASCII has none, and styling nothing still costs the frame the escape
	// sequences around it. Their own cell has no fill of its own, so it takes
	// dr's background like every other bare span - otherwise a dock_bg theme
	// would leave a hole exactly the shape of the cap.
	lc, rc := config.GetDockWorkspaceCapLeft(), config.GetDockWorkspaceCapRight()
	pill := body.Render(" " + label + " ")
	if lc == "" && rc == "" {
		return pill
	}
	caps := dr.background(lipgloss.NewStyle().Foreground(fill))
	return caps.Render(lc) + pill + caps.Render(rc)
}

// dockWindowPill renders one dock_window_list entry with the same oval body
// and caps workspacePill draws, rather than the minimized-only strip's filled
// circle pills: dock_window_list asked to look like the strip it sits beside.
//
// Priority mirrors the minimized-only rendering it replaces: a just-restored
// flash outranks focus, which outranks a blinking request for attention -
// unattainable together in practice (dockWindowNeedsAttention already refuses
// the focused window), but resolved the same way regardless.
func dockWindowPill(label string, focused, highlighted, needsAttention bool, pal overlay.Palette, dr dockRowStyle) string {
	fg := workspacePillFg(focused, pal)
	bold, underline := focused, focused && config.DockPillUnderline
	if highlighted {
		fg, bold, underline = pal.Success, true, false
	}

	fill := workspacePillBg(focused, pal)
	body := sidebarStyle(fill, fg).Bold(bold).Underline(underline)
	// An inverse slab is the loudest mark the grammar has (see workspacePill),
	// spent here on the one state that means "look at this": the blink swaps
	// the pill's own fill and ink rather than picking a colour of its own, so
	// it reads under any theme with nothing new to keep in sync with one.
	capColor := fill
	if needsAttention {
		body = body.Reverse(true)
		capColor = fg
	}

	lc, rc := config.GetDockWorkspaceCapLeft(), config.GetDockWorkspaceCapRight()
	pill := body.Render(label)
	if lc == "" && rc == "" {
		return pill
	}
	caps := dr.background(lipgloss.NewStyle().Foreground(capColor))
	return caps.Render(lc) + pill + caps.Render(rc)
}

// renderDockWorkspaceStrip draws the strip starting at column startX and records
// every pill and arrow it draws into m.dockWorkspaceHits and
// m.dockWorkspaceArrowHits.
//
// The layout is: a bare column, the left gutter, the run of pills, the right
// gutter, then the "+". The gutters exist only while the strip scrolls, and
// hold their columns whether or not there is anything that way, so an arrow
// appearing does not shift the pill under the pointer.
func (m *OS) renderDockWorkspaceStrip(s dockWorkspaceStrip, startX int, dr dockRowStyle) string {
	m.dockWorkspaceHits = m.dockWorkspaceHits[:0]
	m.dockWorkspaceArrowHits = m.dockWorkspaceArrowHits[:0]
	if len(s.Pills) == 0 && s.Add == nil {
		return ""
	}

	pal := dr.pal
	y := m.GetDockbarContentYPosition()
	arrow := dr.background(lipgloss.NewStyle().Foreground(dockStripArrowFg(dr)))

	var b strings.Builder
	b.WriteString(dr.fill(" "))
	x := startX + 1

	gutter := func(glyph string, live bool, delta int) {
		if !s.Scrolls {
			return
		}
		if live {
			b.WriteString(arrow.Render(glyph) + dr.fill(" "))
			m.dockWorkspaceArrowHits = append(m.dockWorkspaceArrowHits, dockWorkspaceArrowHit{
				X0: x, X1: x + dockWorkspaceArrowWidth, Y: y, Delta: delta,
			})
		} else {
			b.WriteString(dr.fill(strings.Repeat(" ", dockWorkspaceArrowWidth)))
		}
		x += dockWorkspaceArrowWidth
	}

	gutter(config.GetDockWorkspaceMoreLeft(), s.MoreLeft, -1)

	drawn := 0
	for i, t := range s.Pills {
		if i > 0 {
			b.WriteString(dr.fill(strings.Repeat(" ", dockWorkspacePillGap)))
			x, drawn = x+dockWorkspacePillGap, drawn+dockWorkspacePillGap
		}
		b.WriteString(workspacePill(t.Label, t.Active, pal, dr))
		m.dockWorkspaceHits = append(m.dockWorkspaceHits, dockWorkspaceHit{
			X0: x, X1: x + t.Width, Y: y, Workspace: t.Workspace,
		})
		x, drawn = x+t.Width, drawn+t.Width
	}
	// A scrolling strip holds its viewport open, so the "+" and the readout
	// behind it stay put as the pills move under them.
	if s.Scrolls && drawn < s.Inner {
		b.WriteString(dr.fill(strings.Repeat(" ", s.Inner-drawn)))
		x += s.Inner - drawn
	}

	gutter(config.GetDockWorkspaceMoreRight(), s.MoreRight, 1)

	if s.Add != nil {
		if len(s.Pills) > 0 {
			b.WriteString(dr.fill(strings.Repeat(" ", dockWorkspacePillGap)))
			x += dockWorkspacePillGap
		}
		b.WriteString(workspacePill(s.Add.Label, false, pal, dr))
		m.dockWorkspaceHits = append(m.dockWorkspaceHits, dockWorkspaceHit{
			X0: x, X1: x + s.Add.Width, Y: y, Workspace: 0,
		})
	}
	return b.String()
}

func (m *OS) renderDock() *lipgloss.Layer {
	fullDock, dockbarYPos := m.renderDockString()
	return lipgloss.NewLayer(fullDock).X(0).Y(dockbarYPos).Z(config.ZIndexDock).ID("dock")
}

// renderDockString returns the dock content and its top row, used both by the
// layer path and the fullscreen fast path.
func (m *OS) renderDockString() (string, int) {
	layout := m.CalculateDockLayout()
	pal := theme.UI()
	dr := currentDockRow(pal)

	sysInfoStyle := dr.background(lipgloss.NewStyle().
		Foreground(pal.FgMute).
		MarginRight(2))

	// The mode label arrives without its caps, so the pill is assembled here
	// rather than found again by searching the string for the cap glyphs. It is
	// the dock's only filled element, so it is the only one that has to earn its
	// contrast: the foreground is picked against whatever colour the mode is,
	// and bold buys the last of the legibility a saturated fill costs.
	modeColor := lipgloss.Color(layout.ModeInfo.Color)
	fill := lipgloss.NewStyle().Background(modeColor).Foreground(theme.ContrastText(modeColor)).Bold(true)
	styledModeText := fill.Render(layout.ModeLabel)
	if lc, rc := config.GetDockModeCapLeft(), config.GetDockModeCapRight(); lc != "" && rc != "" {
		caps := dr.background(lipgloss.NewStyle().Foreground(modeColor))
		styledModeText = caps.Render(lc) + fill.Render(layout.ModeLabel) + caps.Render(rc)
	}

	trailFg := pal.FgMute
	if fg := theme.DockTrailFg(); fg != nil {
		trailFg = fg
	}
	styledTrailText := dr.background(lipgloss.NewStyle().Foreground(trailFg)).Render(layout.TrailText)

	var dockItemsStr strings.Builder
	itemNumber := 1

	// Where each entry lands inside the items block, measured off the styled
	// string as it is built. Turned into screen columns below, once the centring
	// spacer this block is placed against is known.
	type itemSpan struct {
		windowIndex, x0, x1 int
	}
	var itemSpans []itemSpan
	relX := 0

	// Overflow gutters, measured as they are written so a click hit-tests the
	// cells the marker was drawn on. Both sides are held open while the strip
	// scrolls (blank when that end has nothing more), matching the workspace
	// strip's always-open arrow gutters.
	type overflowSpan struct{ x0, x1 int }
	var leftOverflow, rightOverflow overflowSpan
	overflowStyle := dr.background(lipgloss.NewStyle().Foreground(dockStripArrowFg(dr)))
	writeOverflowGutter := func(marker string, live bool) overflowSpan {
		if !layout.Scrolls {
			return overflowSpan{}
		}
		if live {
			dockItemsStr.WriteString(overflowStyle.Render(marker))
			span := overflowSpan{relX, relX + lipgloss.Width(marker)}
			relX = span.x1
			return span
		}
		dockItemsStr.WriteString(dr.fill(strings.Repeat(" ", dockItemOverflowWidth)))
		relX += dockItemOverflowWidth
		return overflowSpan{}
	}
	leftOverflow = writeOverflowGutter("... ", layout.MoreLeft)

	for _, dockItem := range layout.VisibleItems {
		windowIndex := dockItem.WindowIndex
		window := m.Windows[windowIndex]
		isHighlighted := time.Now().Before(window.MinimizeHighlightUntil)

		var chunk string
		if config.DockWindowList {
			// dock_window_list's own look: the same oval body and caps as the
			// workspace strip beside it, rather than the minimized-only strip's
			// filled circle pills.
			needsAttention := m.dockWindowNeedsAttention(windowIndex) && (!config.DockAttentionBlink || dockBlinkOn())
			focused := windowIndex == m.FocusedWindow && !window.Minimizing
			chunk = dockWindowPill(dockItem.Label, focused, isHighlighted, needsAttention, pal, dr)
		} else {
			// A minimized entry rests on the same Panel step the rest of the
			// chrome uses; only the two states worth a saturated fill get one.
			bgColor, fgColor := color.Color(pal.Panel), color.Color(pal.FgDim)
			emphasis := false
			switch {
			case isHighlighted:
				bgColor, emphasis = pal.Success, true
			case windowIndex == m.FocusedWindow && !window.Minimizing:
				bgColor, emphasis = pal.Accent, true
			}
			if emphasis {
				fgColor = theme.ContrastText(bgColor)
			}

			// Flat by default: the caps repeated on every minimized window turned
			// the row into beads. getDockItems pads the label, so the fill alone
			// still reads as a cell.
			caps := dr.background(lipgloss.NewStyle().Foreground(bgColor))
			nameLabel := lipgloss.NewStyle().
				Background(bgColor).
				Foreground(fgColor).
				Bold(emphasis).
				Render(dockItem.Label)
			chunk = caps.Render(config.GetDockPillLeftChar()) +
				nameLabel + caps.Render(config.GetDockPillRightChar())
		}

		if itemNumber > 1 {
			dockItemsStr.WriteString(dr.fill(" "))
			relX++
		}
		dockItemsStr.WriteString(chunk)

		w := lipgloss.Width(chunk)
		itemSpans = append(itemSpans, itemSpan{windowIndex, relX, relX + w})
		relX += w

		itemNumber++
	}

	rightOverflow = writeOverflowGutter(" ...", layout.MoreRight)

	// The strip sits between the mode pill and the stats, and records where each
	// tab landed as it goes: both dock paths render through here, so the hit
	// rects are the drawn geometry rather than a second guess at it.
	styledTabs := m.renderDockWorkspaceStrip(layout.WorkspaceStrip, lipgloss.Width(styledModeText), dr)

	leftInfo := lipgloss.JoinHorizontal(lipgloss.Top,
		styledModeText,
		styledTabs,
		styledTrailText,
	)

	renderWidth := m.GetRenderWidth()

	// The session controls take the bar's right-hand end before anything else is
	// measured, and barWidth is the bar every other block is fitted into. They
	// are built first because whether the leave control is there at all depends
	// on the run path, not on the width, so their span is not something the rest
	// of the layout can infer.
	sessionStrip, sessionCells := m.buildDockSessionStrip()
	barWidth := max(renderWidth-lipgloss.Width(sessionStrip), 0)

	actualLeftWidth := lipgloss.Width(leftInfo)
	centerWidth := lipgloss.Width(dockItemsStr.String())
	// The right block never takes more room than the left block and the dock
	// items leave, so the bar as a whole stays inside the screen.
	rightWidth := max(min(layout.RightWidth, barWidth-actualLeftWidth-centerWidth), 0)

	var rightInfo string
	// notifRule is the run of hairline the message burns down over, drawn into
	// the right-hand end of the separator row below. Empty when nothing is live.
	var notifRule string
	// indicatorSpans records where each surviving mode-indicator glyph landed,
	// relative to the start of rightInfo - populated only in the sysinfo
	// branch below. The absolute columns aren't known until notifX0 is, so
	// this is converted to m.dockIndicatorHits once that's computed.
	var indicatorSpans []indicatorSpan
	focusedWindow := m.GetFocusedWindow()

	// The message is built against the room the left block and the dock items
	// have actually left, not against an estimate, so its width needs no
	// correction afterwards. Correcting it afterwards is what the generic
	// truncation below would do, and the first thing that would cut is the
	// closing cap: the block would lose the shape that makes it part of the bar.
	notif, hasNotif := m.renderNotificationBlock(barWidth, max(barWidth-actualLeftWidth-centerWidth, 0), dr)

	inCopyMode := focusedWindow.CopyModeVisible()
	inImplicitCopyMode := focusedWindow.InImplicitCopyMode()
	switch {
	case hasNotif:
		// The message outranks the help line for its duration. Copy mode is a
		// mode the user is holding and can read the keys for again in a moment;
		// a message is a thing that just happened and will not be repeated.
		rightInfo = notif.Text
		notifRule = notif.Rule
		rightWidth = notif.Width
	case inCopyMode:
		// Take the longest help tier that fits; the copy-mode keys are worth a
		// dock's width but not worth spilling off the end of it.
		tiers := copyModeHelpTiers(focusedWindow.CopyMode.State)
		for i, tier := range tiers {
			rightInfo = renderCopyModeHelp(tier, pal)
			if lipgloss.Width(rightInfo) <= rightWidth || i == len(tiers)-1 {
				break
			}
		}
	case inImplicitCopyMode:
		// A wheel scroll, scrollbar drag, or drag-selection puts a pane into
		// copy mode implicitly, with nothing else announcing it (see
		// EnterCopyModeImplicit's own doc comment) - a pane can sit frozen on
		// an old scrollback view, with live output piling up unseen below,
		// and nothing but a small per-pane border indicator to explain why.
		// This is the dock-level counterpart: unmissable, but still visibly
		// different from the inCopyMode case above, since there is no
		// deliberate vim-navigation session here to give keybinding help for.
		scrollbackLen := 0
		if focusedWindow.Terminal != nil {
			scrollbackLen = focusedWindow.ScrollbackLenSync()
		}
		tiers := implicitCopyModeHelpTiers(focusedWindow.CopyMode.ScrollOffset, scrollbackLen)
		for i, tier := range tiers {
			rightInfo = renderCopyModeHelp(tier, pal)
			if lipgloss.Width(rightInfo) <= rightWidth || i == len(tiers)-1 {
				break
			}
		}
	default:
		var parts []sysInfoPart
		if config.ShowCPU {
			parts = append(parts, sysInfoPart{text: sysInfoStyle.Render(m.GetCPUGraph())})
		}
		if config.ShowRAM {
			parts = append(parts, sysInfoPart{text: sysInfoStyle.Render(m.GetRAMUsage())})
		}
		if config.ShowMouseIndicator {
			parts = append(parts, sysInfoPart{
				text: m.dockIndicatorGlyph(dr, config.GetDockIndicatorMouseGlyph(), m.MouseIndicatorActive(), DockIndicatorMouse),
				kind: DockIndicatorMouse,
			})
		}
		if config.ShowTilingIndicator {
			parts = append(parts, sysInfoPart{
				text: m.dockIndicatorGlyph(dr, config.GetDockIndicatorTilingGlyph(), m.TilingIndicatorActive(), DockIndicatorTiling),
				kind: DockIndicatorTiling,
			})
		}
		if config.ShowFocusFollowsMouseIndicator {
			parts = append(parts, sysInfoPart{
				text: m.dockIndicatorGlyph(dr, config.GetDockIndicatorFocusFollowsMouseGlyph(), m.FocusFollowsMouseIndicatorActive(), DockIndicatorFocusFollowsMouse),
				kind: DockIndicatorFocusFollowsMouse,
			})
		}
		if config.ShowKeysIndicator {
			parts = append(parts, sysInfoPart{
				text: m.dockIndicatorGlyph(dr, config.GetDockIndicatorShowKeysGlyph(), m.ShowKeysIndicatorActive(), DockIndicatorShowKeys),
				kind: DockIndicatorShowKeys,
			})
		}
		// Last, so it is the last thing a narrow dock gives up: it is the one
		// readout here that is news rather than a state the user set.
		if notice := m.UpdateNotice(); notice != "" {
			parts = append(parts, sysInfoPart{
				text: dr.background(lipgloss.NewStyle().Foreground(dr.pal.Warning).Bold(true)).Render(updateNoticeText(notice)),
				kind: DockIndicatorUpdate,
			})
		}
		joiner := dr.fill(" ")
		// The CPU graph is the first thing dropped on a dock too narrow for all
		// the readouts, then RAM, then the mode indicators - the figures a user
		// only glances at give way before the readout they turned on to answer
		// "is this mode actually on".
		for len(parts) > 0 {
			rightInfo = joinSysInfoParts(parts, joiner)
			if lipgloss.Width(rightInfo) <= rightWidth {
				break
			}
			parts = parts[1:]
			rightInfo = ""
		}
		relX := 0
		for i, p := range parts {
			if i > 0 {
				relX += lipgloss.Width(joiner)
			}
			w := lipgloss.Width(p.text)
			if p.kind != DockIndicatorNone {
				indicatorSpans = append(indicatorSpans, indicatorSpan{kind: p.kind, x0: relX, x1: relX + w})
			}
			relX += w
		}
	}
	if w := lipgloss.Width(rightInfo); w > rightWidth {
		rightInfo = truncateToWidth(rightInfo, rightWidth)
	}

	availableSpace := barWidth - actualLeftWidth - rightWidth - centerWidth
	var leftSpacer, rightSpacer int
	if config.DockWindowList && centerWidth > 0 {
		// dock_window_list reads as part of the left block - the workspace
		// count it follows - rather than as a separate thing centred in the
		// bar's middle: one column of daylight, then the pills, then whatever
		// is left goes to the right block's side.
		leftSpacer = min(1, max(availableSpace, 0))
		rightSpacer = availableSpace - leftSpacer
	} else {
		leftSpacer = availableSpace / 2
		rightSpacer = availableSpace - leftSpacer
	}

	if leftSpacer < 0 {
		leftSpacer = 0
		rightSpacer = 0
	}
	if rightSpacer < 0 {
		rightSpacer = 0
	}

	// The message block's own columns, taken from the spacers this pass drew
	// rather than from the bar's right-hand end. The block is the last thing in
	// the bar, so everything in front of it added up is where it starts, and the
	// burn rule above it is placed from the same number.
	notifX0 := actualLeftWidth + leftSpacer + centerWidth + rightSpacer
	m.notifHit = notifHitZones{
		Active:    hasNotif,
		X0:        notifX0,
		X1:        notifX0 + rightWidth,
		DismissX0: notifX0 + rightWidth - notif.DismissW,
		Y:         m.GetDockbarContentYPosition(),
	}

	// The entries' screen columns, now that the spacer in front of them is known.
	// Recorded from the geometry this pass drew, so a click hit-tests the bar the
	// user is looking at rather than the one a later state would produce.
	m.dockItemHits = m.dockItemHits[:0]
	itemsX, itemY := actualLeftWidth+leftSpacer, m.GetDockbarContentYPosition()
	for _, s := range itemSpans {
		m.dockItemHits = append(m.dockItemHits, dockItemHit{
			X0: itemsX + s.x0, X1: itemsX + s.x1, Y: itemY, WindowIndex: s.windowIndex,
		})
	}
	// The indicator glyphs' screen columns, mirroring dockItemHits above: the
	// right-hand block is right-aligned within rightWidth starting at notifX0,
	// so its actual first column is the tail end of that field rather than
	// notifX0 itself.
	m.dockIndicatorHits = m.dockIndicatorHits[:0]
	if len(indicatorSpans) > 0 {
		base := notifX0 + rightWidth - lipgloss.Width(rightInfo)
		for _, s := range indicatorSpans {
			m.dockIndicatorHits = append(m.dockIndicatorHits, dockIndicatorHit{
				X0: base + s.x0, X1: base + s.x1, Y: itemY, Kind: s.kind,
			})
		}
	}

	m.dockOverflowHits = m.dockOverflowHits[:0]
	recordOverflow := func(span overflowSpan) {
		if span.x1 > span.x0 {
			m.dockOverflowHits = append(m.dockOverflowHits, dockOverflowHit{
				X0: itemsX + span.x0, X1: itemsX + span.x1,
				Y: itemY, Overflowed: layout.TruncatedCount,
			})
		}
	}
	recordOverflow(leftOverflow)
	recordOverflow(rightOverflow)

	// Padding this style adds (rightInfo is right-aligned, so any padding
	// lands before rightInfo's own already-rendered content) is the only part
	// of this Render call dr.background actually reaches; rightInfo's own
	// styling, once rendered, carries its own colours to the end.
	paddedRightInfo := dr.background(lipgloss.NewStyle().Width(rightWidth).Align(lipgloss.Right)).Render(rightInfo)

	dockBar := lipgloss.JoinHorizontal(
		lipgloss.Top,
		leftInfo,
		dr.background(lipgloss.NewStyle().Width(leftSpacer)).Render(""),
		lipgloss.NewStyle().Render(dockItemsStr.String()),
		dr.background(lipgloss.NewStyle().Width(rightSpacer)).Render(""),
		paddedRightInfo,
	)

	// Backstop: whatever the parts add up to, the bar stops where the session
	// controls begin. The controls are appended after it, so an overfull bar
	// loses its own right-hand end and never the strip.
	if lipgloss.Width(dockBar) > barWidth {
		dockBar = truncateToWidth(dockBar, barWidth)
	}

	// The strip's screen columns, now that the bar in front of it is drawn.
	// Recorded from this pass for the reason the minimized entries are: whether
	// the leave control exists at all comes from the run path, so a handler that
	// recomputed the columns would need to re-derive that too and could disagree
	// with the frame the user clicked.
	m.dockSessionHits = m.dockSessionHits[:0]
	sessionX := barWidth + 1 // the strip opens with a bare column
	for _, c := range sessionCells {
		m.dockSessionHits = append(m.dockSessionHits, dockSessionHit{
			X0: sessionX, X1: sessionX + c.Width, Y: itemY, Action: c.Action,
		})
		sessionX += c.Width
	}
	dockBar += sessionStrip

	// Keyed on the glyph as well as the width: the separator character follows
	// the border style, which is switchable from the settings menu, and a
	// width-only key served the old hairline until the next resize.
	if sepChar := config.GetWindowSeparatorChar(); m.cachedSeparatorWidth != renderWidth || m.cachedSeparatorChar != sepChar {
		m.cachedSeparator = strings.Repeat(sepChar, renderWidth)
		m.cachedSeparatorWidth = renderWidth
		m.cachedSeparatorChar = sepChar
	}

	separator := lipgloss.NewStyle().
		Width(renderWidth).
		Foreground(theme.NotificationRule()).
		Render(m.cachedSeparator)

	// The message burns down over the hairline directly above it, across the
	// block's own columns. The lit run replaces that stretch of the separator
	// rather than being drawn on top of it, so the row is still exactly one
	// screen wide.
	//
	// It is placed at the block's recorded first column. Pinning it to the right
	// edge of the screen was the same thing only while the bar ran to that edge:
	// the session controls hold the last columns now, so the burn was drawn
	// under them, a rule's width away from the message it belonged to.
	if ruleWidth := lipgloss.Width(notifRule); ruleWidth > 0 && notifX0 < renderWidth {
		if room := renderWidth - notifX0; ruleWidth > room {
			notifRule, ruleWidth = truncateToWidth(notifRule, room), room
		}
		hairline := lipgloss.NewStyle().Foreground(theme.NotificationRule())
		sepChar := config.GetWindowSeparatorChar()
		separator = hairline.Render(strings.Repeat(sepChar, notifX0)) + notifRule +
			hairline.Render(strings.Repeat(sepChar, renderWidth-notifX0-ruleWidth))
	}

	dockbarYPos := m.GetRenderHeight() - config.DockHeight()
	if config.DockbarPosition == "top" {
		dockbarYPos = 0
	}
	dockbarParts := []string{separator, dockBar}
	if !config.ShowDockSeparator {
		dockbarParts = dockbarParts[1:]
	}
	if config.DockbarPosition == "top" && len(dockbarParts) == 2 {
		dockbarParts[0], dockbarParts[1] = dockbarParts[1], dockbarParts[0]
	}

	fullDock := lipgloss.JoinVertical(lipgloss.Left, dockbarParts...)
	return fullDock, dockbarYPos
}
