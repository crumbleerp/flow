# Flow identity

Approved design 01 uses the Unbounded ≈ glyph (U+2248). All four SVGs
use outlined paths with transparent backgrounds and require no installed fonts.

| Background | Full logo | Standalone symbol |
| --- | --- | --- |
| Dark | [logo.svg](../assets/logo.svg) | [symbol.svg](../assets/symbol.svg) |
| Light | [logo-light.svg](../assets/logo-light.svg) | [symbol-light.svg](../assets/symbol-light.svg) |

The full logo uses a 155 × 50 frame. The symbol occupies a 30 × 23 slot,
aligned to its right edge. The visible gap to the F is 13.64 units.
The wordmark uses Unbounded Medium (500), size 40, tracking −3%.
The symbol uses weight 900. Scale the artwork uniformly.

On dark surfaces use #C4B4FF with white. On light surfaces use #8E51FF
with #2B2B3B. Use the standalone symbol for compact placements.

## Repository banner

[header.png](assets/header.png) is a 2000 × 700 illustration of parallel contract reviews.
Use 50 px panel headers and 184 × 60 px nodes. Center each icon and label
as a group inside its node. Headers and nodes use Google Sans at 20 px with
weight 550. Code uses Google Sans Code at 18 px with 27 px line spacing.
The caption and attribution use Google Sans. Keep the approved Unbounded mark and the white Crumble / xlsft
attribution in the lower left when updating the illustration.

Render the backdrop with the GLSL from Clarity's BackgroundGlow.vue. The
current still uses a 2240 × 1560 viewport at 92 seconds, cropped at (100, 440)
and color matched to the Clarity header. Use the original made_by.svg at
(48, 593). The front panel begins at (270, 227) and ends at x = 1730.
The rear panels begin at y = 122 and y = 121. Keep code outside the credit.
