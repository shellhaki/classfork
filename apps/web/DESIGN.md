# How the web app looks

A room full of colour: every student's machine has its own, and black means "look here".

- Tokens are in `src/index.css`, the six machine colours in `src/Blocks.tsx`. Use them, not other colours.
- A machine's colour is worked out from its id. The tile on the dashboard, the student's own screen and the teacher's copy of it all share it.
- Tiles are plain colour with a name and a state. No patterns, icons or pictures on them: with 30 tiles that is noise.
- A stuck student's tile turns black with yellow text and moves to the front. A waiting machine is sand. An error has a red ring and says what is wrong.
- Yellow holds the join code, the teacher's own machine and a held Ctrl key.
- The blocks are for screens with nothing else on them: the way in, and waiting for a machine.
- The front page shows real recordings of the live server at normal speed, and a 3D class that forks in the time we measured. When a number in `docs/results.md` changes, change it there too.
- Onest for everything except terminals, which use the system's mono font. We serve Onest ourselves (SIL Open Font License).
- Rounded shapes and flat colour. No shadows, gradients or thin outlines.
- 30 students fit a 1366 by 768 screen without scrolling.
- Logo rules are in `.hstack/ui/logo/USAGE.md`.

Dropped on 28 December 2026 after review: a dark green version, a white register with a serif font, and patterns on the tiles.
