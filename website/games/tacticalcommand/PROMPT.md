Create a single-file, turn-based browser strategy game (HTML, CSS, and vanilla JavaScript) called "Theatre Command".

Core Scope (Vertical Slice):
- Build a clean, readable 2D node-and-route tactical map (like Risk meets Mini Metro) rather than a complex hex grid, with 10-12 connected strategic territories.
- Include a Theatre Selector on the start screen with "Europe" playable right now (and 4 locked/stubbed entries in a `THEATRES` data object: Middle East, Central Africa, Americas, SE Asia so I can expand them easily).
- Player picks one of 3 playable nations in Europe, while AI controls the other 2.

Faction Personalities (Data-Driven `FACTIONS` Config):
Store each nation's traits as explicit numerical modifiers and AI weights so I can tweak balance easily:
- Britain: High tactical defense & flanking bonus (+25% defense/counterattack), lower starting & per-turn supply income (-20% resources). AI prioritizes holding choke points and counter-attacking overextended enemies.
- Germany: High production efficiency & attack power (+25% attack & reinforcement speed), rigid AI behavior (always pushes the front line aggressively, rarely retreats or flanks).
- France (or third regional power): Balanced supply and defensive fortification bonus (+20% fort strength), cautious AI that builds up large stacks before advancing.

Turn Structure & Mechanics:
- Each turn has 3 simple phases:
  1. Supply: Territories generate resources based on faction modifiers; player deploys new units to owned nodes.
  2. Maneuver & Attack: Click an owned node, then click an adjacent enemy node to attack (or friendly node to reinforce). Combat resolves with clear dice/stat math showing faction modifiers in a compact battle log.
  3. End Turn: AI factions execute their moves with brief visual highlights so the player can follow what happened.
- Win Condition: Capture all enemy capital/command nodes in the theatre.

UI & Code Architecture:
- Dark tactical map aesthetic using HTML5 Canvas or crisp SVG nodes/lines, paired with a clean side panel for selected territory info, faction traits, and battle logs.
- Keep all Theatre maps, Node connections, and Faction stats in structured JSON/JS objects at the top of the file.
- Zero external dependencies so it runs directly in any modern browser.
