[![pacseek](https://img.shields.io/static/v1?label=pacseek&message=v1.8.7&color=1793d1&style=for-the-badge&logo=archlinux)](https://aur.archlinux.org/packages/pacseek/)
[![pacseek-bin](https://img.shields.io/static/v1?label=pacseek-bin&message=v1.8.7&color=1793d1&style=for-the-badge&logo=archlinux)](https://aur.archlinux.org/packages/pacseek-bin/)

[![GitHub Workflow Status](https://img.shields.io/github/actions/workflow/status/moson-mo/pacseek/build.yml?branch=main)](https://github.com/moson-mo/pacseek/actions) 
[![Go Report Card](https://goreportcard.com/badge/github.com/moson-mo/pacseek)](https://goreportcard.com/report/github.com/moson-mo/pacseek)

<img src="/assets/pacseek.png" align="left" width="64"/>

# pacseek
## A terminal user interface for searching and installing Arch Linux packages

pacseek is terminal user interface which allows you to browse and search through the Arch Linux package databases as well as the Arch User Repository. Packages can be installed/uninstalled with the <kbd>ENTER</kbd> key.

![pacseek](https://github.com/moson-mo/pacseek/blob/main/assets/pacseek_animation.gif?raw=true?inline=true)

Package installation / removal is done with an AUR helper.   
In the default configuration, [yay](https://github.com/Jguer/yay) is being used.  
You can change this in the settings -> `Install command` / `AUR Install command`

There are some [examples for configuring other helpers](https://github.com/moson-mo/pacseek/wiki/Configuration#examples-for-other-aur-helpers) or even makepkg.
<br/>
<br/>

### Features

* Search for packages in the Arch repositories and AUR
  * by: name / name & description
  * method: contains / starts-with
* AI search: describe what you want to do and get a list of packages⁵
  * with the Antigravity or Claude CLI, the Gemini or Claude API, your own API or command
  * Customizable prompt
* Auto-suggest (disabled by default)
* Customizable commands for
  * Installing / Removing packages¹
  * Update all packages¹
  * Update repo packages
  * Show PKGBUILD³
* Adjustable appearance
  * Color schemes
  * Border styles
  * Component sizes / proportions
  * Glyph styles
* ASCII mode for non unicode terminals
* Sortable search results by
  * Package name
  * Source
  * Installed state
  * Modified date
  * Popularity²
* Caching of
  * Search results
  * Package information
* Configurable AUR /rpc endpoint URL
* Display PKGBUILD file
* Search for upgrades / show list of upgradable packages⁴
* Show a list of all installed packages
* News feed
  * Shown on upgrades screen
  * Feed URL(s) can be changed
  * Clicking on an item will `xdg-open` the URL to the article

¹ (By default, `yay` is being used to install/remove/upgrade packages. You can change this in the settings)  
² (only applicable to AUR packages)  
³ (by default `curl` & `less` are used. Can be changed in the settings)  
⁴ (requires `fakeroot` to be installed)  
⁵ (needs to be set up first, see [Configuration](#configuration))
<br/>
<br/>

### Libraries used

* [tview](https://github.com/rivo/tview)
* [fuzzysearch](https://github.com/lithammer/fuzzysearch)
* [go-alpm](https://github.com/Jguer/go-alpm)
* [go-cache](https://github.com/patrickmn/go-cache)
* [goaurrpc](https://github.com/moson-mo/goaurrpc)
* [chroma](https://github.com/alecthomas/chroma)
* [gofeed](https://github.com/mmcdole/gofeed)
<br/>

### How to build / run / install

**Install with pacman (Arch Linux, EndeavourOS, ...)**

Every change on the `main` branch is built and published as a package.  
Add the repository to the end of `/etc/pacman.conf`:

```
[hiten011]
SigLevel = Optional TrustAll
Server = https://github.com/hiten011/pacseek/releases/download/repo
```

Then install pacseek. This also replaces the version from the AUR:

```
$ sudo pacman -Syu hiten011/pacseek
```

From then on, updates come with your normal system updates (`yay` or `sudo pacman -Syu`).  
Note: the packages are not signed.

**Build it yourself**

```
$ git clone https://github.com/hiten011/pacseek.git
$ cd pacseek
$ go build .
$ ./pacseek
```

Or use `makepkg -si` instead of `go build .` to install it as a package.  
The original pacseek is available as an [AUR package](https://aur.archlinux.org/packages/pacseek/).
<br/>
<br/>

### Navigation / Usage

You can either use the keyboard or mouse to navigate through the different components.  
While the search bar is focused, use the <kbd>ENTER</kbd> key to search for packages.  

With <kbd>TAB</kbd> you can navigate to the package list. Use the cursor keys to navigate within the list.  
To install/remove a package, press <kbd>ENTER</kbd>.  

With <kbd>CTRL</kbd>+<kbd>T</kbd> (or `pacseek --ai "edit videos"`) you can switch to the AI search.  
Describe what you want to do and press <kbd>ENTER</kbd>. Up to 20 packages are listed: the ones you have installed first, then the best matches.  
The three best are marked with a ★. `Why` in the package details tells you why a package has been chosen.  
Only packages that exist in the repositories or the AUR are shown. That doesn't mean they are safe: check the PKGBUILD of AUR packages before you install them.  

The settings form can be opened with <kbd>CTRL</kbd>+<kbd>S</kbd>.
To quit pacseek, you can use <kbd>CTRL</kbd>+<kbd>Q</kbd>, <kbd>CTRL</kbd>+<kbd>C</kbd> or <kbd>ESC</kbd>.
<br/>
<br/>

### Configuration

You change all configuration options from the settings screen (<kbd>CTRL</kbd>+<kbd>S</kbd>).  
The configuration file (json format) can be found at `~/.config/pacseek/config.json`

No AI is preset. The first time you use the AI search, pacseek asks whether to set one up.
You can change it later with `AI search model` in the settings. Pick one of these, try it with `Test` and `Save` it:

| Option | What it needs |
|---|---|
| Antigravity CLI | `agy` installed and signed in (`agy login`) |
| Gemini API | a Gemini API key, or the environment variable `GEMINI_API_KEY` |
| Claude API | an Anthropic API key, or `ANTHROPIC_API_KEY`. API calls are billed to your account |
| Claude CLI | `claude` installed and signed in |
| Own API | the URL of an OpenAI compatible API (Ollama, OpenRouter, ...), a model and maybe a key |
| Own command | a command that gets the request on stdin and prints one `package-name \| reason` per line |

Keys you enter are stored in `~/.config/pacseek/ai-keys.json`, readable only by you.

Your description and the names of the packages you have installed (without dependencies) are sent to the AI.

The AI looks for packages in two lists in `~/.cache/pacseek`: one with the packages of your pacman databases and one with all AUR packages.
The AUR list (about 15 MB) is downloaded with the first AI search and updated once a day.
The APIs and the Claude CLI can only search these lists. The Antigravity CLI has no read-only mode: it works on throwaway copies of the lists and may run shell commands, but only in the sandbox of `agy` (no network, no access to your other files outside of the temp folders). Without a working sandbox, or if your own `agy` rules forbid it, the search fails. Rules that allow more in your `agy` settings still apply. Your request is visible to other users of the computer in its process list.
If you use your own command, run it with a read-only access to this directory: it is started there.

To change the prompt, copy [ai_prompt.md](internal/config/ai_prompt.md) to `~/.config/pacseek/ai-prompt.md` and edit it.
<br/>
<br/>

More detailed information regarding usage and configuration can be found in the [Wiki](https://github.com/moson-mo/pacseek/wiki/) or manpage: `man pacseek`
