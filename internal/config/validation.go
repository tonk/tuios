package config

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// ValidationError represents a validation error or warning
type ValidationError struct {
	Field   string
	Key     string
	Message string
}

// ValidationResult contains all validation errors and warnings
type ValidationResult struct {
	Errors   []ValidationError
	Warnings []ValidationError
}

// HasErrors returns true if there are any errors
func (vr *ValidationResult) HasErrors() bool {
	return len(vr.Errors) > 0
}

// HasWarnings returns true if there are any warnings
func (vr *ValidationResult) HasWarnings() bool {
	return len(vr.Warnings) > 0
}

// ValidateConfig validates the user configuration
func ValidateConfig(cfg *UserConfig) *ValidationResult {
	result := &ValidationResult{
		Errors:   []ValidationError{},
		Warnings: []ValidationError{},
	}

	normalizer := NewKeyNormalizer()

	// Validate all keybinding sections
	validateSection := func(sectionName string, section map[string][]string) {
		for _, keys := range section {
			// An empty list is only ever reached by explicitly writing `action =
			// []`, which is the documented way to unbind an action and hand its
			// key back to the shell (see the config file's own header comment).
			// It can never happen by accident, so it is not a warning here; an
			// unbound *essential* action still gets its own warning below.
			if len(keys) == 0 {
				continue
			}

			// Validate each key
			for _, key := range keys {
				valid, errMsg := normalizer.ValidateKey(key)
				if !valid {
					result.Errors = append(result.Errors, ValidationError{
						Field:   sectionName,
						Key:     key,
						Message: errMsg,
					})
				}
			}
		}
	}

	// Validate leader key
	if cfg.Keybindings.LeaderKey != "" {
		valid, errMsg := normalizer.ValidateKey(cfg.Keybindings.LeaderKey)
		if !valid {
			result.Errors = append(result.Errors, ValidationError{
				Field:   "keybindings",
				Key:     "leader_key",
				Message: errMsg,
			})
		}
	}

	// Validate all sections
	validateSection("window_management", cfg.Keybindings.WindowManagement)
	validateSection("workspaces", cfg.Keybindings.Workspaces)
	validateSection("layout", cfg.Keybindings.Layout)
	validateSection("mode_control", cfg.Keybindings.ModeControl)
	validateSection("system", cfg.Keybindings.System)
	validateSection("navigation", cfg.Keybindings.Navigation)
	validateSection("restore_minimized", cfg.Keybindings.RestoreMinimized)
	validateSection("prefix_mode", cfg.Keybindings.PrefixMode)
	validateSection("window_prefix", cfg.Keybindings.WindowPrefix)
	validateSection("minimize_prefix", cfg.Keybindings.MinimizePrefix)
	validateSection("workspace_prefix", cfg.Keybindings.WorkspacePrefix)
	validateSection("debug_prefix", cfg.Keybindings.DebugPrefix)
	validateSection("tape_prefix", cfg.Keybindings.TapePrefix)
	validateSection("terminal_mode", cfg.Keybindings.TerminalMode)

	// Validate enum appearance options (warn on unknown values; they fall back to defaults)
	validateAppearanceEnums(cfg, result)

	// Validate the tape section (warn on an unknown autorun mode)
	validateTapeConfig(cfg, result)

	// Validate the notifications section (warn on a duration that would put a
	// message back under the accessibility floor)
	validateNotificationsConfig(cfg, result)

	// Validate the env section (warn on a key that can't be exported as a
	// POSIX environment variable)
	validateEnvConfig(cfg, result)

	// Validate the classroom section (warn on a config that turns the
	// trainer console on but can't actually let anyone use it)
	validateClassroomConfig(cfg, result)

	// Check for keybinding conflicts (same key bound to multiple actions)
	conflicts := findConflicts(cfg, normalizer)
	for key, actions := range conflicts {
		// Only warn if the conflict is in the same mode/context
		// (keys in different modes can overlap, like 'n' in window mode vs terminal mode)
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "keybindings",
			Key:     key,
			Message: fmt.Sprintf("Key '%s' is bound to multiple actions: %s", key, strings.Join(actions, ", ")),
		})
	}

	// Check for essential actions that should have keybindings
	essentialActions := map[string]string{
		"new_window":          "window_management",
		"close_window":        "window_management",
		"enter_terminal_mode": "mode_control",
		"enter_window_mode":   "mode_control",
		"quit":                "mode_control",
	}

	for action, section := range essentialActions {
		if !hasKeybinding(cfg, section, action) {
			result.Warnings = append(result.Warnings, ValidationError{
				Field:   section,
				Key:     action,
				Message: fmt.Sprintf("Essential action '%s' has no keybinding - TUIOS may be difficult to use", action),
			})
		}
	}

	// On macOS, warn about using alt+ instead of opt+ for better UX. A key the
	// defaults ship with is left alone: the user never wrote it, so there is
	// nothing for them to change, and some defaults (alt+` among them) have
	// no opt+ spelling that would still match.
	if normalizer.IsMacOS() {
		defaults := DefaultConfig().Keybindings
		checkMacOSAltUsage := func(sectionName string, section, defaultSection map[string][]string) {
			for action, keys := range section {
				for _, key := range keys {
					keyLower := strings.ToLower(strings.TrimSpace(key))
					if slices.Contains(defaultSection[action], key) {
						continue
					}
					// Warn if using alt+ (suggest opt+ instead for macOS consistency)
					if strings.HasPrefix(keyLower, "alt+") {
						result.Warnings = append(result.Warnings, ValidationError{
							Field:   sectionName,
							Key:     key,
							Message: fmt.Sprintf("Action '%s': On macOS, consider using 'opt+' instead of 'alt+' for consistency with your keyboard (⌥ Option key)", action),
						})
					}
				}
			}
		}

		// Check all sections for alt+ usage on macOS
		checkMacOSAltUsage("window_management", cfg.Keybindings.WindowManagement, defaults.WindowManagement)
		checkMacOSAltUsage("workspaces", cfg.Keybindings.Workspaces, defaults.Workspaces)
		checkMacOSAltUsage("layout", cfg.Keybindings.Layout, defaults.Layout)
		checkMacOSAltUsage("mode_control", cfg.Keybindings.ModeControl, defaults.ModeControl)
		checkMacOSAltUsage("system", cfg.Keybindings.System, defaults.System)
		checkMacOSAltUsage("prefix_mode", cfg.Keybindings.PrefixMode, defaults.PrefixMode)
		checkMacOSAltUsage("window_prefix", cfg.Keybindings.WindowPrefix, defaults.WindowPrefix)
		checkMacOSAltUsage("minimize_prefix", cfg.Keybindings.MinimizePrefix, defaults.MinimizePrefix)
		checkMacOSAltUsage("workspace_prefix", cfg.Keybindings.WorkspacePrefix, defaults.WorkspacePrefix)
	}

	return result
}

// validateTapeConfig warns when tape.autorun holds a value outside its allowed
// set. An unknown value silently falls back to the safe default ("ask"), so a
// typo would otherwise go unnoticed. An empty value is left to the default.
func validateTapeConfig(cfg *UserConfig, result *ValidationResult) {
	value := cfg.Tape.Autorun
	if value == "" || slices.Contains(TapeAutorunModes, value) {
		return
	}
	result.Warnings = append(result.Warnings, ValidationError{
		Field:   "tape",
		Key:     "autorun",
		Message: fmt.Sprintf("'%s' is not a valid value (allowed: %s); falling back to default", value, strings.Join(TapeAutorunModes, ", ")),
	})
}

// minReadableNotification is the shortest message lifetime this config will
// accept without complaint. Below about four seconds a status line is a time
// limit on reading content with no way to extend it, which is the WCAG 2.2.1
// failure the old 1500ms default was. The value is not enforced, because a user
// who has read the warning and wants a faster bar is entitled to one; it is
// reported so the choice is a choice.
const minReadableNotification = 4

// validateNotificationsConfig warns when a configured message lifetime is short
// enough to be unreadable. Negative and zero values are not warned about: they
// mean "unset" and leave the default in place.
func validateNotificationsConfig(cfg *UserConfig, result *ValidationResult) {
	check := func(key string, seconds int) {
		if seconds <= 0 || seconds >= minReadableNotification {
			return
		}
		result.Warnings = append(result.Warnings, ValidationError{
			Field: "notifications",
			Key:   key,
			Message: fmt.Sprintf("%ds is shorter than the %ds needed to read a message; it is applied as written but is an accessibility (WCAG 2.2.1) failure",
				seconds, minReadableNotification),
		})
	}
	check("duration", cfg.Notifications.Duration)
	check("warning_duration", cfg.Notifications.WarningDuration)
	check("error_duration", cfg.Notifications.ErrorDuration)

	agent := &cfg.Notifications.Agent
	if _, _, err := ParseQuietHours(agent.QuietHours); err != nil {
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "notifications.agent",
			Key:     "quiet_hours",
			Message: fmt.Sprintf("%v; ignored, so alerts are never silenced by the clock", err),
		})
	}
	if _, ok := ParseAgentSoundMode(agent.SoundMode); !ok {
		result.Warnings = append(result.Warnings, ValidationError{
			Field: "notifications.agent",
			Key:   "sound_mode",
			Message: fmt.Sprintf("%q is not one of %s; falling back to %q",
				agent.SoundMode, strings.Join(AgentSoundModeNames, ", "), defaultAgentSoundMode),
		})
	}
	if agent.SoundCooldownSeconds != nil && *agent.SoundCooldownSeconds < 0 {
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "notifications.agent",
			Key:     "sound_cooldown_seconds",
			Message: "a negative gap is not a thing; falling back to the default",
		})
	}
	if agent.SettleSeconds != nil && *agent.SettleSeconds < 0 {
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "notifications.agent",
			Key:     "settle_seconds",
			Message: "a negative wait is not a thing; falling back to the default",
		})
	}
}

// envKeyPattern matches a name that every shell and exec.Cmd.Env agree is a
// well-formed environment variable: it excludes '=' (which would corrupt the
// "KEY=VALUE" pairs env vars are transmitted as) and whitespace/control
// characters, which POSIX shells can't reference at all.
var envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// validateEnvConfig warns when a [env] key isn't a well-formed environment
// variable name. It is still exported as written - some tools deliberately
// use non-POSIX names - but a stray space or "=" in a key is almost always a
// typo, so it's worth flagging.
func validateEnvConfig(cfg *UserConfig, result *ValidationResult) {
	keys := make([]string, 0, len(cfg.Env))
	for key := range cfg.Env {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if envKeyPattern.MatchString(key) {
			continue
		}
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "env",
			Key:     key,
			Message: fmt.Sprintf("%q is not a standard environment variable name (letters, digits, underscore, not starting with a digit); it is still exported as written", key),
		})
	}
}

// validateClassroomConfig warns when [classroom] is configured in a way that
// can't do anything: trainer_console on with no trainer_users to grant it to,
// or with no trainee_pattern to match any session against, and when
// trainee_pattern doesn't compile as a regular expression at all. None of
// these are treated as hard errors - an inert or malformed [classroom]
// section fails safe (nobody can cross-attach) rather than refusing to start
// the whole config.
func validateClassroomConfig(cfg *UserConfig, result *ValidationResult) {
	c := &cfg.Classroom

	if c.TraineePattern != "" {
		if _, err := CompileTraineePattern(c.TraineePattern); err != nil {
			result.Warnings = append(result.Warnings, ValidationError{
				Field:   "classroom",
				Key:     "trainee_pattern",
				Message: fmt.Sprintf("%q is not a valid regular expression: %v; the trainer console will match nothing", c.TraineePattern, err),
			})
		}
	}

	if !c.TrainerConsole {
		return
	}
	if len(c.TrainerUsers) == 0 {
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "classroom",
			Key:     "trainer_users",
			Message: "trainer_console is enabled but trainer_users is empty; nobody is allowed to use the trainer console",
		})
	}
	if c.TraineePattern == "" {
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "classroom",
			Key:     "trainee_pattern",
			Message: "trainer_console is enabled but trainee_pattern is empty; the trainer console will list no sessions",
		})
	}
}

// validateAppearanceEnums warns when an enum appearance option holds a value
// outside its allowed set. Such values silently fall back to defaults, so a
// typo would otherwise go unnoticed. Empty values are left to the defaults.
func validateAppearanceEnums(cfg *UserConfig, result *ValidationResult) {
	checkEnum := func(key, value string, allowed []string) {
		if value == "" {
			return
		}
		if slices.Contains(allowed, value) {
			return
		}
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "appearance",
			Key:     key,
			Message: fmt.Sprintf("'%s' is not a valid value (allowed: %s); falling back to default", value, strings.Join(allowed, ", ")),
		})
	}

	switch cfg.Debug.ShowKeyPosition {
	case "", "bottom-right", "top-right", "top-left":
	default:
		result.Warnings = append(result.Warnings, ValidationError{Field: "debug", Key: "show_key_position",
			Message: fmt.Sprintf("'%s' is not a valid value (allowed: bottom-right, top-right, top-left); falling back to default", cfg.Debug.ShowKeyPosition)})
	}
	if v := cfg.Debug.ShowKeyScale; v != 0 && v != 1 && v != 2 {
		result.Warnings = append(result.Warnings, ValidationError{Field: "debug", Key: "show_key_scale",
			Message: fmt.Sprintf("%d is not a valid value (allowed: 1, 2); falling back to default", v)})
	}

	checkEnum("border_style", cfg.Appearance.BorderStyle, BorderStyles)
	checkEnum("dockbar_position", cfg.Appearance.DockbarPosition,
		[]string{"bottom", "top", "hidden"})
	checkEnum("sidebar.position", cfg.Appearance.Sidebar.Position,
		[]string{"left", "right", "hidden"})
	if cfg.Appearance.Sidebar.Workspaces != "" {
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "appearance.sidebar.workspaces",
			Message: "no longer used: panes name their own workspace, and switching lives on the dock and alt+1..9",
		})
	}
	checkEnum("click_to_type", cfg.Appearance.ClickToType, ClickToTypeModes)
	checkEnum("scrollbar.style", cfg.Appearance.Scrollbar.Style, ScrollbarStyles)
	checkEnum("whichkey_position", cfg.Appearance.WhichKeyPosition,
		[]string{"bottom-right", "bottom-left", "top-right", "top-left", "center"})
	checkEnum("window_title_position", cfg.Appearance.WindowTitlePosition, WindowTitlePositions)
	checkEnum("focus_after_close", cfg.Appearance.FocusAfterClose,
		[]string{"first", "previous"})
	checkEnum("clock_position", cfg.Appearance.ClockPosition,
		[]string{"left", "center", "right"})
	validateTitleFormat(cfg.Appearance.WindowTitleFormat, "window_title_format", knownTitlePlaceholders, result)
	validateTitleFormat(cfg.Appearance.InitialTitleFormat, "initial_title_format", knownInitialTitlePlaceholders, result)
	validateScrollbar(cfg, result)

	checkHexColor := func(key, value string) {
		if value == "" || hexColorPattern.MatchString(value) {
			return
		}
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "appearance",
			Key:     key,
			Message: fmt.Sprintf("'%s' is not a valid hex color (e.g. \"#89b4fa\"); falling back to the theme default", value),
		})
	}
	checkHexColor("clock_fg_color", cfg.Appearance.ClockFgColor)
	checkHexColor("clock_bg_color", cfg.Appearance.ClockBgColor)
}

// hexColorPattern matches the one colour literal the config accepts.
var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// validateScrollbar warns about the scrollbar's free-form keys, which no enum
// covers: the two glyphs have to measure exactly one cell or they would shift
// the content column they float over, and the tint is either a keyword or a hex
// literal. Each falls back to the style's default, so the frame stays drawable.
func validateScrollbar(cfg *UserConfig, result *ValidationResult) {
	sb := cfg.Appearance.Scrollbar

	checkGlyph := func(key, value string) {
		if value == "" || lipgloss.Width(value) == 1 {
			return
		}
		result.Warnings = append(result.Warnings, ValidationError{
			Field:   "appearance",
			Key:     "scrollbar." + key,
			Message: fmt.Sprintf("'%s' is %d cells wide; the scrollbar is one column, so the default glyph is used instead", value, lipgloss.Width(value)),
		})
	}
	checkGlyph("thumb", sb.Thumb)
	if sb.Track != ScrollbarTrackNone {
		checkGlyph("track", sb.Track)
	}

	if sb.Tint == "" || slices.Contains(ScrollbarTints, sb.Tint) || hexColorPattern.MatchString(sb.Tint) {
		return
	}
	result.Warnings = append(result.Warnings, ValidationError{
		Field: "appearance",
		Key:   "scrollbar.tint",
		Message: fmt.Sprintf("'%s' is not a valid value (allowed: %s, or #RRGGBB); falling back to default",
			sb.Tint, strings.Join(ScrollbarTints, ", ")),
	})
}

// knownTitlePlaceholders are the placeholders FormatWindowTitle expands.
var knownTitlePlaceholders = []string{"{title}", "{index}", "{cwd}"}

// knownInitialTitlePlaceholders are the placeholders FormatInitialTitle
// expands. A separate list from knownTitlePlaceholders: {title}/{index}/{cwd}
// describe an existing window being displayed, none of which exist yet at
// the point initial_title_format runs (window creation, before the shell has
// reported anything).
var knownInitialTitlePlaceholders = []string{"{user}"}

// titlePlaceholderPattern matches anything written as a placeholder, so a typo
// like {name} can be reported instead of being rendered literally in the title.
var titlePlaceholderPattern = regexp.MustCompile(`\{[^{}]*\}`)

func validateTitleFormat(format, key string, known []string, result *ValidationResult) {
	if key == "window_title_format" && format == WindowTitleFixed {
		return
	}
	for _, placeholder := range titlePlaceholderPattern.FindAllString(format, -1) {
		if slices.Contains(known, placeholder) {
			continue
		}
		result.Warnings = append(result.Warnings, ValidationError{
			Field: "appearance",
			Key:   key,
			Message: fmt.Sprintf("'%s' is not a known placeholder (allowed: %s); it will be shown literally",
				placeholder, strings.Join(known, ", ")),
		})
	}
}

// findConflicts finds keys that are bound to multiple actions within the same context
func findConflicts(cfg *UserConfig, normalizer *KeyNormalizer) map[string][]string {
	// Define action groups by context - actions in different contexts can share keys
	tilingModeActions := []string{
		"select_window_1", "select_window_2", "select_window_3", "select_window_4",
		"select_window_5", "select_window_6", "select_window_7", "select_window_8", "select_window_9",
		"select_window_10",
		"swap_left", "swap_right", "swap_up", "swap_down",
	}

	nonTilingModeActions := []string{
		"snap_corner_1", "snap_corner_2", "snap_corner_3", "snap_corner_4",
		"snap_left", "snap_right", "snap_fullscreen", "unsnap",
	}

	selectionModeActions := []string{
		"copy_selection", "paste_clipboard", "clear_selection",
	}

	// Create sets for quick lookup
	tilingSet := make(map[string]bool)
	for _, action := range tilingModeActions {
		tilingSet[action] = true
	}
	nonTilingSet := make(map[string]bool)
	for _, action := range nonTilingModeActions {
		nonTilingSet[action] = true
	}
	selectionSet := make(map[string]bool)
	for _, action := range selectionModeActions {
		selectionSet[action] = true
	}

	// Collect all keybindings
	allSections := []map[string][]string{
		cfg.Keybindings.WindowManagement,
		cfg.Keybindings.Workspaces,
		cfg.Keybindings.Layout,
		cfg.Keybindings.ModeControl,
		cfg.Keybindings.System,
		cfg.Keybindings.Navigation,
	}

	// Map keys to actions within each context
	keyToActions := make(map[string][]string)

	for _, section := range allSections {
		for action, keys := range section {
			expandedKeys := normalizer.ExpandKeys(keys)
			for _, key := range expandedKeys {
				// Normalize keys, but preserve case for single letters (M vs m are different keys)
				normalizedKey := normalizeKeyForConflictDetection(key)
				keyToActions[normalizedKey] = append(keyToActions[normalizedKey], action)
			}
		}
	}

	// Find conflicts - only warn if actions are in the same context
	conflicts := make(map[string][]string)
	for key, actions := range keyToActions {
		if len(actions) > 1 {
			// Remove duplicates
			uniqueActions := make(map[string]bool)
			for _, action := range actions {
				uniqueActions[action] = true
			}

			// Check if any actions conflict (are in the same context)
			var conflictingActions []string
			for action := range uniqueActions {
				// Determine action's context
				contexts := []bool{
					tilingSet[action],
					nonTilingSet[action],
					selectionSet[action],
				}

				// If action is in a specific context, check for conflicts with other actions in same context
				for otherAction := range uniqueActions {
					if action == otherAction {
						continue
					}

					// Check if both are in the same context (not counting "always active" actions)
					inTiling := tilingSet[action] && tilingSet[otherAction]
					inNonTiling := nonTilingSet[action] && nonTilingSet[otherAction]
					inSelection := selectionSet[action] && selectionSet[otherAction]

					// Both are "always active" (not in any specific context)
					bothAlwaysActive := !contexts[0] && !contexts[1] && !contexts[2] &&
						!tilingSet[otherAction] && !nonTilingSet[otherAction] && !selectionSet[otherAction]

					if inTiling || inNonTiling || inSelection || bothAlwaysActive {
						// Real conflict - same context
						conflictingActions = append(conflictingActions, action)
						break
					}
				}
			}

			// Only add to conflicts if we found real conflicts
			if len(conflictingActions) > 0 {
				var actionList []string
				for action := range uniqueActions {
					actionList = append(actionList, action)
				}
				conflicts[key] = actionList
			}
		}
	}

	return conflicts
}

// normalizeKeyForConflictDetection normalizes keys for conflict detection
// Preserves case for single letters (M vs m are different keys in Bubbletea)
// Lowercases everything else for consistent comparison
func normalizeKeyForConflictDetection(key string) string {
	trimmed := strings.TrimSpace(key)

	// If it's a single letter, preserve case (M and m are different keys)
	if len(trimmed) == 1 && ((trimmed[0] >= 'a' && trimmed[0] <= 'z') || (trimmed[0] >= 'A' && trimmed[0] <= 'Z')) {
		return trimmed
	}

	// For everything else (ctrl+m, shift+tab, etc.), normalize to lowercase
	return strings.ToLower(trimmed)
}

// hasKeybinding checks if an action has at least one keybinding in a specific section
func hasKeybinding(cfg *UserConfig, sectionName, action string) bool {
	var section map[string][]string

	switch sectionName {
	case "window_management":
		section = cfg.Keybindings.WindowManagement
	case "workspaces":
		section = cfg.Keybindings.Workspaces
	case "layout":
		section = cfg.Keybindings.Layout
	case "mode_control":
		section = cfg.Keybindings.ModeControl
	case "system":
		section = cfg.Keybindings.System
	case "prefix_mode":
		section = cfg.Keybindings.PrefixMode
	case "window_prefix":
		section = cfg.Keybindings.WindowPrefix
	case "minimize_prefix":
		section = cfg.Keybindings.MinimizePrefix
	case "workspace_prefix":
		section = cfg.Keybindings.WorkspacePrefix
	default:
		return false
	}

	if keys, ok := section[action]; ok && len(keys) > 0 {
		return true
	}

	return false
}
