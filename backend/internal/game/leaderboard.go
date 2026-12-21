package game

import "time"

// LeaderboardWindow je délka klouzavého okna týdenního žebříčku (SPEC-2.3.md §2.1):
// do žebříčku na webu i do období `week` v API se počítají zachycení a penalizace
// s received_at >= now − LeaderboardWindow.
const LeaderboardWindow = 7 * 24 * time.Hour
