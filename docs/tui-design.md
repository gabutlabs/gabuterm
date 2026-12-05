# TUI Design Direction

## Direction

Gabuterm is a keyboard-first SSH profile manager. Its interface should feel like a carefully made terminal utility: calm, direct, and quick to scan.

**Dials:** ENERGY 1 / RHYTHM 2 / MOTION 1.

## Decisions

- **Color:** adaptive ink and muted neutrals respect the user's terminal theme; forest green marks the current selection and focused field.
- **Layout:** the profile list stays primary; wide terminals add selected-profile details beside it, while narrow terminals stack the same information.
- **Session tabs:** a slim tab row keeps Profiles and each live SSH shell in one TUI; the active tab uses the existing focus accent and closed sessions remain labelled until dismissed.
- **Tab controls:** `Ctrl+B` is the app prefix: `n`/`p` cycles tabs, `0` returns to Profiles, `1`–`9` selects a session, `x` closes the active session, and `q` quits Gabuterm. A doubled prefix sends Ctrl+B to the remote shell.
- **Typography:** use the terminal's native typeface so host and port values remain easy to scan and aligned with familiar terminal work.
- **Spacing:** one outer frame separates each task; compact rows preserve room for several profiles without turning every field into a card.
- **Focus:** a single `›` marker and green label identify the active row or field, giving keyboard users a clear position.
- **Motion:** no animation; immediate redraws keep navigation predictable and match the terminal setting.
