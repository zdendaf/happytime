package game

// Parta (SPEC-2.2.md): hráči, kteří chytí tutéž šťastnou nebo datovou minutu a potkají se
// (signál přenesený mezi telefony), si body vynásobí. Pravidla jsou tady, bez HTTP a DB.

import (
	"math"
	"time"
)

const (
	// PartyJoinWindow je okno připojení po vzniku party (SPEC-2.2.md §4.2). Výchozí hodnota,
	// ladí se podle reálného průběhu; nikdy nepřesáhne konec minuty + tolerance.
	PartyJoinWindow = 20 * time.Second

	// PartyMaxMembers je nejvyšší počet členů party včetně zakladatele.
	PartyMaxMembers = 10

	// PartyMaxPerDay je nejvyšší počet part denně (založených i připojených) na hráče.
	PartyMaxPerDay = 3

	partyMaxTenths  = 30 // strop skupinového násobku ×3,0
	partyStepTenths = 5  // +0,5 za každého dalšího člena
)

// GroupMultiplierTenths vrací skupinový násobek v desetinách pro n členů party:
// min(3,0; 1,0 + 0,5 × (n − 1)). Pro n < 1 (a tedy bez party) platí ×1,0.
func GroupMultiplierTenths(n int) int {
	if n < 1 {
		n = 1
	}
	return min(10+partyStepTenths*(n-1), partyMaxTenths)
}

// RawScore vrací nezaokrouhlené body před skupinovým násobkem:
// base × sec × day × personal × usage (osobní a usage násobek v desetinách).
// Hodnoty jsou násobky 0,01, takže se do float64 ukládají bez ztráty významné pro zaokrouhlení.
func RawScore(base, secMult, dayMult, personalTenths, usageTenths int) float64 {
	return float64(base*secMult*dayMult*personalTenths*usageTenths) / 100
}

// ApplyGroup vrací body = round(raw × skupinový násobek). Zaokrouhluje se jednou, 0,5 nahoru;
// počítá se celočíselně nad setinami, aby výsledek nezáležel na chybě float64.
func ApplyGroup(raw float64, groupTenths int) int {
	hundredths := int64(math.Round(raw * 100))
	return int((hundredths*int64(groupTenths) + 500) / 1000)
}
