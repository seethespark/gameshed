## Phase 2, growing up (a bit)

Add the following features

1. Adherance to the STS standards, found in ../standards
2. Logins, both username/password and OAuth (Google). Consider using WorkOS or similar. Long lived logins as this isn't a high security application.
3. Add role based access control.  Two roles to start with, regular users and administrators.
4. Telemetary, meaning how many people are using each game, how long are they spending playing each game (mean and median), errors and load times. Only visible to admins.
5. Feedback, smiley faces and textbox only for logged in users. Results only visible only to admins.
6. Voting for games, more votes moved them higher in the list. Results only visible to admins.
7. Add tiers with gates for games and features. All games and features should be gated. Set by admins.
8. Add groups, including families. I imagine a premium family tier later on but this allows the capability not the full build of that. A group could be staff too which would allow me to test new games in prod before release.
9. Build the multiplayer service (rename room service). Only logged in users can use multi player. Keep payloads as small as possible. Fast is good. 
10. Multi-player for each game.  Use standard library for each so adding multiplayer in the future is easy and consistent. 
11. Expand features of simple games. Tactical Command gets it's regions and more features, Helium High gets choosable characters and other ideas covered in the spec. 