# AI search - design

## Why

Search only matches the text that is typed. Searching the AUR for "video editor" does not return `davinci-resolve` or `losslesscut-bin`.
AI search is for when you know what you want to do, but not what the package is called.

## What it does

- `CTRL+T` switches the search box between normal and AI search. `pacseek --ai "edit videos"` starts in AI search. The title of the search box shows when it is on.
- `ENTER` sends the description to an AI, which names about 20 packages. Names that don't exist in the repositories or the AUR are dropped and the best 10 are listed, in the order the AI gave.
- Everything after that (details, PKGBUILD, install, sorting, cache) works as for any other search.
- Settings: `AI provider` (`AI command` or `Claude API`), `AI command`, `Claude API model`.
- The prompt is a text file. `~/.config/pacseek/ai-prompt.md` replaces the built-in one when it exists, for both providers.

## Rules

- The description is passed to the command on stdin, never as part of the shell command.
- Only names found in the package databases reach the list, and so the install command.
- The API key is read from `ANTHROPIC_API_KEY`. It is not stored: `config.json` is readable by other users.
- When an AI search starts, the old list and selection are cleared, so that `ENTER` can't act on a package that is about to be replaced.
- The AI gets 2 minutes to answer.
- No new dependencies.

## Approaches

1. **The AI names packages, pacseek checks them (chosen).** One AI call, same code for both providers. Can miss new or obscure packages.
2. The AI searches with tools. Finds obscure packages, but is slower, needs a tool loop per provider and still depends on keyword search.
3. An existing MCP server (`arch-ops-server`). Needs Python, looks up repository packages by exact name only and can also install and remove packages.

A Claude Code skill was considered for the prompt. It would only work with Claude Code, so a plain file is used for all providers.

## Not included

A reason for each pick, cancelling a running search, other API providers (they can be used through `AI command`).
