Create a single-file browser game (HTML, CSS, and vanilla JavaScript using HTML5 Canvas) called "Helium High".

Core Gameplay & Physics:
- Side-scrolling 2D game where the player controls a floating character/creature.
- Gravity constantly pulls the player downward.
- Floating helium balloons spawn at varying altitudes and drift across the screen. Eating (colliding with) a balloon gives the player a burst of upward lift, increases their buoyancy/size slightly, and adds points.
- Buoyancy gradually leaks over time so the player has to keep eating balloons to stay airborne.
- Controls: Arrow keys or WASD to steer horizontally and nudge vertically (with limited thrust so balloon lift remains the primary way to stay up).

Altitude & Lose Conditions:
- Ground Zone (bottom): Touching the ground crashes the player -> Game Over ("Grounded!").
- Sun / Heat Zone (top 15% of screen): Entering this glowing upper zone builds up a visible "Heat" meter. If Heat reaches 100%, the player overheats, pops/loses control, and falls -> Game Over ("Flew too close to the sun!"). Leaving the heat zone lets Heat cool down slowly.

Hazards & World Polish:
- Spawn occasional flying birds/hawks that cross the screen; hitting one knocks the player downward and drains buoyancy.
- Include a parallax scrolling background showing recognizable world landmark silhouettes (e.g., Eiffel Tower, Pyramids, Big Ben, Statue of Liberty, Mount Fuji) passing by as distance increases.
- Clean HUD showing Score, Distance, and a Heat warning bar.
- Include a Start screen and an instant Restart button on Game Over.

Code Structure:
- Put all tunable physics constants (gravity, balloon lift, leak rate, heat build rate, spawn rates) in a single `CONFIG` object at the top of the script so I can easily adjust game feel.
- Keep the code clean, well-commented, and free of external dependencies so I can open the HTML file directly in Chrome/Firefox.
