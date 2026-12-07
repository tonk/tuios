-- Pick a pass(1) entry from the list below; the password is copied to the
-- clipboard (pass show -c) so you can paste it into any window with
-- Ctrl+Shift+V, Shift+Insert, or middle-click. The tape never sees the secret
-- — only the entry names below live in this file.
--
-- Edit ENTRIES, then run with:
--   tuios tape run examples/lua/pass_picker.lua
-- Or copy this file into your tape directory (`tuios tape dir`) and play it
-- from the tape manager (Ctrl+B, T).
--
-- While the picker is open: type a number (or use fzf if installed) to choose.
-- Ctrl+C cancels the picker. Esc / Ctrl+P stop the whole tape.

local ENTRIES = {
	"email/gmail",
	"work/github",
	"ssh/bastion",
}

local function sh_quote(s)
	return "'" .. tostring(s):gsub("'", "'\\''") .. "'"
end

if #ENTRIES == 0 then
	tuios.notify("ENTRIES is empty — add pass entry names at the top of this tape", "warning")
	return
end

local quoted = {}
for _, entry in ipairs(ENTRIES) do
	quoted[#quoted + 1] = sh_quote(entry)
end

local origin = tuios.focused_window_id()

tuios.new_window("pass")
tuios.sleep(400)

-- Offer the list in the new window. Prefer fzf when present; otherwise bash's
-- select. pass show -c puts the first line of the entry on the clipboard and
-- clears it after a short timeout (pass's default is 45s).
tuios.type(string.format(
	[[entries=( %s )
if command -v fzf >/dev/null 2>&1; then
  e=$(printf '%%s\n' "${entries[@]}" | fzf --prompt='pass> ' --height=100%% --border --no-multi)
  if [ -n "$e" ]; then pass show -c "$e"; else echo cancelled; fi
else
  PS3='pass> '
  select e in "${entries[@]}"; do
    if [ -n "$e" ]; then pass show -c "$e"; else echo cancelled; fi
    break
  done
fi]],
	table.concat(quoted, " ")
))
tuios.enter()

-- GPG unlock can take a while; 3 minutes is plenty for pinentry + pick.
local picker = tuios.focused_window_id()
if tuios.wait_until("Copied|cancelled", 180000, picker) then
	local content = tuios.window_content(picker)
	tuios.sleep(300)
	tuios.close_window(picker)
	if origin ~= "" then
		tuios.focus(origin)
	end
	if content:find("cancelled") and not content:find("Copied") then
		tuios.notify("Pass picker cancelled", "info")
	else
		tuios.notify("Password on clipboard — paste with Ctrl+Shift+V", "success")
	end
else
	tuios.notify("Timed out waiting for a pass selection", "warning")
end
