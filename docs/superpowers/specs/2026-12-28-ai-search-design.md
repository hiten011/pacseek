# AI search - design

## Why

Search only matches the text that is typed. Searching the AUR for "video editor" does not return `davinci-resolve` or `losslesscut-bin`.
AI search is for when you know what you want to do, but not what the package is called.

## What it does

- `CTRL+T` switches the search box between normal and AI search. `pacseek --ai "edit videos"` starts in AI search. The title of the search box shows when it is on.
- `ENTER` sends the description and the names of the explicitly installed packages to an AI. It looks for matching packages in two local lists and names up to 20, each with a reason.
- Installed packages come first, then the rest, best match first. The first three picks are marked. The reason is shown as "Why" in the package details.
- Everything after that (details, PKGBUILD, install, sorting, cache) works as for any other search.
- Settings: `AI provider` (`AI command` or `Claude API`), `AI command`, `Claude API model`.
- The prompt is a text file. `~/.config/pacseek/ai-prompt.md` replaces the built-in one when it exists, for both providers.

## Package lists

Written to `~/.cache/pacseek`, one package per line, for the AI to search with Grep.

- `official_packages.txt`: from the local pacman databases, on every search.
- `aur_packages.txt`: from `packages-meta-ext-v1.json.gz`, which the AUR publishes. Downloaded when older than a day. An old list is used when the download fails.

## Rules

- The description is passed to the command on stdin, never as part of the shell command.
- Only names found in the package databases reach the list, and so the install command.
- The default command has no web access and can only read the folder with the lists (`--restricted`).
- The API can't read local files. pacseek runs the searches for it, in these two files only.
- The API key is read from `ANTHROPIC_API_KEY`. It is not stored: `config.json` is readable by other users.
- When an AI search starts, the old list and selection are cleared, so that `ENTER` can't act on a package that is about to be replaced.
- The AI gets 2 minutes to answer.
- No new dependencies.

## Approaches

Tried with 6 requests each on Claude Haiku and Sonnet.

1. **The AI searches local package lists (chosen).** About 11 s, no invented names, nothing leaves the computer but the request and the names of installed packages.
2. The AI names packages from memory. 3 to 6 s, about 5 % invented names, misses new packages.
3. The AI looks packages up on the AUR or Arch Wiki website. Both block AI tools.
4. The AI searches the web. About 21 s, still invents names with Haiku.
5. An existing MCP server (`arch-ops-server`). Needs Python, looks up repository packages by exact name only and can also install and remove packages.

A Claude Code skill was considered for the prompt. It would only work with Claude Code, so a plain file is used for all providers.

## Not included

Cancelling a running search, other API providers (they can be used through `AI command`).
