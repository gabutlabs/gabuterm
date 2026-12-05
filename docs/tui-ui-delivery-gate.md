# TUI UI Delivery Gate

Scope: the terminal screens for saved server profiles, CRUD forms, password entry, host-key confirmation, delete confirmation, and temporary SSH session tabs.

Design read: keyboard-first SSH profile manager for technical users, restrained terminal utility style, ENERGY 1 / RHYTHM 2 / MOTION 1. The user brief supplies the direction; rationale is recorded in `tui-design.md`.

## Hard Gate

- R-02 PASS: no em dash appears in TUI source or design copy (`rg` check returned no matches).
- R-03 PASS: list and form views stay within tested widths 40, 76, and 120 columns and heights 16 and 24.
- R-17 PASS: the interface displays saved profile values only; it invents no statistics.
- R-18 PASS: no testimonials, people, or customer identities are shown.
- R-23 PASS: no visual assets were created; the text wordmark and list/form structure follow the user's request.
- R-24 PASS: every listed CRUD, connection, and tab action has a screen transition or service command and is covered by keyboard tests.
- R-25 PASS: the contrast checker reports text ratios above 4.5:1; panel boundaries exceed 3:1 on the tested light and dark backgrounds.
- R-26 PASS: add, edit, delete, connect, trust, cancel, and save keys have working handlers.
- R-27 PASS: the list has loading, empty, and error notices; errors can be retried with `r`.
- R-28 PASS: no FAQ is present.
- R-32 PASS: navigation is keyboard-only with visible `›` focus and active-tab markers.
- R-33 PASS: changes are implemented in Go source; no external patching script was used.
- R-34 PASS: adaptive colors support light and dark terminal themes.
- R-35 PASS: `go test ./...`, `go test -race ./...`, `go vet ./...`, and `CGO_ENABLED=0 go build ./...` passed; model tests exercise the documented keyboard paths and screen states.
- R-36 PASS: no security, compliance, customer, or performance claims are displayed.
- R-37 PASS: the user's simple and elegant direction and the design dials are recorded in `tui-design.md`.
- R-38 PASS: real profile data is shown; blank form fields remain blank.
- R-39 PASS: all actions, including `Ctrl+B` tab controls, have keyboard labels and visible focus; state messages include text.
- R-40 PASS: the TUI uses no media, external scripts, or reported performance metrics.

## Purpose Gate

- R-01 PASS: no gradients or glows are used.
- R-04 PASS: `›` marks keyboard focus and `→` maps local and remote tunnel endpoints.
- R-06 PASS: the terminal's native typeface keeps endpoint values aligned, as recorded in `tui-design.md`.
- R-07 PASS: no background texture or grid is used.
- R-08 PASS: the endpoint arrow carries mapping meaning; no decorative button arrows are used.
- R-09 PASS: no decorative badges are used.
- R-10 PASS: no glass effects are used.
- R-12 PASS: no shadows are used.
- R-13 PASS: no glow is used; the forest-green accent marks current focus and selection.
- R-14 PASS: no feature-card grid is used.
- R-19 PASS: no animation is used; navigation redraws immediately.
- R-22 PASS: no illustrations are used.

## Liveliness

- Dials PASS: ENERGY 1 / RHYTHM 2 / MOTION 1 are explicit in `tui-design.md`.
- Consistency PASS: wide layouts place details beside the list; narrow layouts stack them; forms remain focused on editing; SSH tabs use the same restrained palette.
- Focal point PASS: selection, active field, password, host-key identity, and active SSH tab each lead their screen.
- Whitespace PASS: one framed task area separates the working content from the header and key hints.
- Accent PASS: forest green is reserved for current selection and focus.
- Motif PASS: `›` repeats as the selection, field-focus, and active-tab marker.
- Design read PASS: stated before implementation and recorded above.

## Craftsmanship and Quality Locks

- C-1 PASS: color, layout, typography, spacing, focus, and motion reasons are recorded in `tui-design.md`.
- C-2 PASS: tests cover list actions, form navigation/save, tunnel toggle, password connect/cancel, trust, delete confirmation, tab isolation, switching, input, resize, close, and shutdown cleanup.
- C-3 PASS: every screen serves profile selection, editing, or connection.
- C-4 PASS: empty/loading/error states, keyboard operation, adaptive themes, terminal bounds, independent session screens, and closed-session states are covered.
- C-5 PASS: no testimonials or unsupported claims are shown.
- R-05 PASS: the layout is organized around selecting or editing an SSH profile, with no dashboard template.
- R-11 PASS: rounded corners are limited to task panels; fields and key hints are not pill-shaped.
- R-15 PASS: no generic marketing CTA is used.
- R-16 PASS: interface copy avoids marketing buzzwords.
- R-20 PASS: saved SSH endpoints, tunnel details, and host-key review identify the product's real work.
- R-21 PASS: adaptive colors respect the user's terminal theme.
- R-29 PASS: three adaptive neutrals and one forest-green accent form the palette.
- R-30 PASS: the layout does not imitate a named product.
- R-31 PASS: major visual choices have one-line reasons in `tui-design.md`.

## UI Skill Checklist

- Palette PASS: adaptive neutrals and green accent are documented in `tui-design.md`.
- Accent PASS: green marks only selection and focus.
- Copy PASS: no decorative emoji are used.
- Rhythm PASS: list layout changes with available terminal size; forms use a single editing frame.
- Shapes PASS: no bento grid, fake terminal window, pricing layout, or meaningless color stripe is used.
- Headline PASS: no pill or eyebrow badge is used.
- Controls PASS: all displayed keyboard controls have behavior.
- Motion PASS: no motion is used.
- Effects PASS: no glass, glow, or shadow is used; borders are limited to task panels.
- Status PASS: the focus marker denotes a real active row or field.
- Decision PASS: the list prioritizes the saved profile and its SSH endpoint.
- Data PASS: displayed hosts, users, ports, and tunnel values come from profile data.
- Form content PASS: real values are shown and blank fields stay blank.
- States PASS: empty, loading, and error states have explanatory text and actions.
- Resilience PASS: responsive layout and keyboard paths are covered by TUI tests.
- Media PASS: the terminal screens contain no media or third-party scripts.

## Human Skill Checklist

- Contrast PASS: the supplied checker verified text colors; panel borders exceed the 3:1 non-text threshold on tested light and dark backgrounds.
- Boundaries PASS: adaptive panel borders exceed 3:1 on the tested backgrounds.
- Focus PASS: the active row, form field, and SSH tab use a visible accent marker.
- Keyboard PASS: documented actions are tested without a pointer.
- States PASS: loading, empty, error, password, trust, and confirmation states are visible.
- Reflow PASS: terminal width and height tests confirm the tested list and form views stay inside the viewport.
- Affordances PASS: key hints name each action; pointer and mobile-specific behavior do not apply to a terminal UI.
