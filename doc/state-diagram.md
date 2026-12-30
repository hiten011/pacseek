# pacseek state diagram

Where each key takes you in the pacseek TUI. The box that has focus has a double border (except with `-a`: ASCII mode shows no focus border difference).

## Starting pacseek

Focus always begins in **1. Search box** (with `-s`: in **5. Settings**).

| Command | What happens |
|---|---|
| `pacseek` | Empty search; the right side shows key help |
| `pacseek pdf` | The search is already run |
| `pacseek -r core,extra pdf` | Limits pacman repositories; AUR results still appear |
| `pacseek -d pdf` | Searches names AND descriptions, for this run only |
| `pacseek -d` | Empty search box; searches typed there include descriptions |
| `pacseek -d "pdf editor"` | Quotes for more than one word; matched as one phrase |
| `pacseek --ai "edit videos"` | Asks an AI for packages; searches typed later go to the AI too |
| `pacseek --ai` | Empty search box in AI search |
| AI search without a set up AI | Asks "Do you want to set up AI?". Yes opens the AI setup, No keeps the normal search |
| `-i` | Installed packages are listed |
| `-u` | Upgrades are shown on the right |
| `-ui` | Both of the above |
| `pacseek -s` | Settings are open and focused (starts in 5). A search term, `-i` and `-u` are ignored |
| `-a` | ASCII look |
| `-m` | Monochrome look |
| `-h`, `--help` | Prints help and exits (no TUI) |

Without `-d`, the saved "Search by" setting decides (default: names only). `-i` and `-u` are ignored when a search term is given.

## Diagram

Each box lists the keys you can press there; `→ 2` means the key takes you to state 2. The arrows show which states lead to which. Keys in **Works everywhere** are not repeated in the other boxes, and have no arrows.

```mermaid
flowchart LR
    start(["start"]) --> s1
    s1["<b>1. Search box</b><br>type text<br>Enter: search<br>(empty = installed list)<br>Tab / Down → 2<br>Ctrl+Right → 3 or 5"]
    s2["<b>2. Package list</b><br>Up / Down, k / j: move<br>Up on top row, Ctrl+Up → 1<br>Right / Tab → 3, 4 or 5<br>Tab, nothing on right → 1<br>Enter: install, or<br>REMOVE if installed → 7<br>Shift+N S I M P V: sort"]
    s3["<b>3. Package details</b><br>Up / Down: scroll<br>Left → 2<br>Tab → 1"]
    s4["<b>4. PKGBUILD</b><br>arrows: scroll<br>Esc / Ctrl+P: close → 2<br>Ctrl+Left → 2<br>Tab → 1"]
    s5["<b>5. Settings</b><br>Opened by Ctrl+S / -s<br>Tab / Down: next field<br>Up: previous field<br>Space / Enter: change<br>Esc: discard, close → 1<br>Ctrl+S: close → 1<br>Ctrl+Left → 1 or 2"]
    s6["<b>6. Upgrades panel</b><br>click Sysupgrade → 7<br>click Rebuild / Update → 7<br>click package name: details<br>click new version → 4"]
    s7["<b>7. Running a command</b><br>yay / paru / other<br>when done → back"]
    s8["<b>8. Save changes?</b><br>Tab: choose Yes / No<br>Enter → exit"]
    all["<b>Works everywhere</b><br>Ctrl+S → 5<br>Ctrl+P → 4<br>Ctrl+G → 6<br>Ctrl+U / Ctrl+A → 7<br>Ctrl+L: installed<br>Ctrl+T: AI search<br>Ctrl+N: help<br>Ctrl+B: about<br>Ctrl+O: website<br>Ctrl+W: clear cache<br>Shift+Left / Right: resize<br>Ctrl+Q / Esc: quit<br>(→ 8 if unsaved)"]

    s1 <--> s2
    s1 <--> s3
    s1 <--> s5
    s2 <--> s3
    s2 <--> s4
    s2 <--> s5
    s2 --> s6
    s4 --> s1
    s6 --> s4
    s6 --> s7
    s2 <--> s7
    s8 --> done(["exit"])
```

## Works everywhere (states 1 to 6)

| Key | What happens | Goes to |
|---|---|---|
| Ctrl+S | Open settings, or close them | 5, or 1 when closing |
| Ctrl+P | Open PKGBUILD of the selected package, or close it | 4, or 2 when closing |
| Ctrl+G | Show upgrades | 6 |
| Ctrl+L | List installed packages | stays |
| Ctrl+T | Switch AI search on or off. The search box is titled "AI search" while it is on | stays |
| Ctrl+N | Show key help (nothing visible while the PKGBUILD viewer is open) | stays |
| Ctrl+B | Show about (nothing visible while the PKGBUILD viewer or settings are open) | stays |
| Ctrl+O | Open the selected package's website | stays |
| Ctrl+W | Clear cache | stays |
| Shift+Left / Shift+Right | Resize the list | stays |
| Ctrl+U | System upgrade | 7 |
| Ctrl+A | AUR upgrade (the separate AUR command if set, else the system upgrade command) | 7 |
| Ctrl+Q | Quit | exit, or 8 if settings are unsaved |
| Esc | Quit from 1, 2, 3 and 6, same as Ctrl+Q, unless auto-suggest is enabled. In 4 and 5 it closes the panel | exit, 8, or closes panel |
| Ctrl+C | Quit at once, no save question | exit |
| Mouse | Click a box to focus it; click URLs to open them | clicked box, or stays |

## 1. Search box

| Key | What happens | Goes to |
|---|---|---|
| Type text | Edits the search | stays |
| Enter | 2+ characters: search. Empty: list installed packages. 1 character: error message. Results appear in the list, closest match selected | stays |
| Enter, in AI search | Asks the AI for packages that fit your description. The list is empty while waiting, then shows up to 20 packages: installed ones first, then the best matches. The three best are marked with a star, the details show why | stays |
| Tab | Go to the package list | 2 |
| Down | Go to the package list. Does not leave the box when auto-suggest is enabled in settings | 2 |
| Ctrl+Right | Enter the right side: settings if open, else details if longer than the screen | 5 or 3, else stays |

## 2. Package list

| Key | What happens | Goes to |
|---|---|---|
| Up / Down, k / j | Move. The right side shows that package's details (this also replaces an open PKGBUILD, settings or upgrades panel) | stays |
| Up on the top row, Ctrl+Up | Go to the search box | 1 |
| Right | Enter the right side: PKGBUILD or settings if open, else details if longer than the screen | 3, 4 or 5, else stays |
| Tab | Same as Right, but goes to the search box when there is nothing on the right to enter | 3, 4, 5 or 1 |
| Enter | **Not installed: runs the install command. Installed: runs the REMOVE command.** pacseek does not ask for confirmation first | 7 |
| Shift+N | Sort by name | stays |
| Shift+S | Sort by source | stays |
| Shift+I | Sort by installed | stays |
| Shift+M | Sort by last modified | stays |
| Shift+P | Sort by popularity | stays |
| Shift+V | Sort by votes | stays |

## 3. Package details

You can enter this box only when the details are longer than the screen (marked `...`).

| Key | What happens | Goes to |
|---|---|---|
| Up / Down | Scroll | stays |
| Left | Go to the package list | 2 |
| Tab | Go to the search box | 1 |

## 4. PKGBUILD viewer

Opened by Ctrl+P when a package is selected. If "Show PKGBUILD internally" is off in settings, Ctrl+P runs the configured command in the terminal instead.

| Key | What happens | Goes to |
|---|---|---|
| Arrows | Scroll | stays |
| Esc, Ctrl+P | Close the viewer | 2 |
| Ctrl+Left | Go to the package list; the viewer stays open | 2 |
| Tab | Go to the search box; the viewer stays open | 1 |

## 5. Settings

Opened by Ctrl+S or `-s`.

| Key | What happens | Goes to |
|---|---|---|
| Tab, Down | Next field. On the last button, leaves settings | stays, or 1 |
| Up | Previous field | stays |
| Ctrl+Up on the first field | Go to the package list | 2 |
| Up / Down in a drop-down | Work the drop-down; use Tab or Ctrl+Up / Ctrl+Down to move on | stays |
| Space, Enter | Toggle checkbox, press button or open drop-down | stays |
| "Search by" = "Name & Description" | The permanent way to include descriptions in searches | stays |
| "AI search model", Enter or click | Opens the AI setup over the whole screen: pick a provider, fill in its fields, Test, Save or Back. Esc goes back, then closes | stays |
| "Apply & Save" button | Writes `~/.config/pacseek/config.json`; also ends the `-d` override for this run | stays |
| "Defaults" button | Restores and saves the defaults | stays |
| Esc | Close and discard unsaved field changes | 1 |
| Ctrl+S | Close; unsaved changes stay pending (asked about on quit) | 1 |
| Ctrl+Left | Back to the previous box; settings stay open | 1 or 2 |

## 6. Upgrades panel

Opened by Ctrl+G or `-u`. It is shown on the right; focus stays where it was.

| Key | What happens | Goes to |
|---|---|---|
| Mouse click "Sysupgrade" | Upgrade the system | 7 |
| Mouse click "Refresh" (shown when the list came from cache) | Reload the list | stays |
| Mouse click a package name | Shows its details and selects it (Ctrl+P and Ctrl+O then work) | stays |
| Mouse click the new version | Opens its PKGBUILD | 4 |
| Mouse click "Rebuild / Update" (AUR packages) | Runs the install command | 7 |
| Ctrl+P, Ctrl+O | Do nothing until a package is selected, in the list or by clicking its name | stays |

## 7. Running a command

The TUI is hidden and your yay, paru or other command has the terminal. You get here with Enter in the package list, Ctrl+U, Ctrl+A, "Sysupgrade" or "Rebuild / Update".

| Key | What happens | Goes to |
|---|---|---|
| (command finishes) | Returns to the box you were in | previous box |
| Enter, after a failed command | The error is shown with "Press ENTER to return to pacseek" | previous box |

## 8. Save changes?

Shown only when quitting with unsaved settings.

| Key | What happens | Goes to |
|---|---|---|
| Tab, Left, Right | Choose Yes or No | stays |
| Enter | Confirm. Yes saves; both Yes and No quit | exit |
