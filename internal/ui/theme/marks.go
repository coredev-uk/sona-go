package theme

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

var dolbyAtmos struct {
	once sync.Once
	svg  *ui.SVG
}

// DolbyAtmos is the Dolby Atmos wordmark (the double-D and "Atmos") as a
// single-colour SVG that takes the text colour, like an icon: show it with
// ui.Icon(c, theme.DolbyAtmos()).FontSize(h), which sets its height (it is
// about 7 times as wide). The mark is a Dolby trademark, not Lucide:
// icons/README.md says where it comes from and under what terms.
func DolbyAtmos() *ui.SVG {
	dolbyAtmos.once.Do(func() {
		data, err := iconFiles.ReadFile("icons/marks/dolby-atmos.svg")
		if err != nil {
			panic(err) // embedded
		}
		s, err := ui.ParseSVG(data)
		if err != nil {
			panic(fmt.Sprintf("theme: Dolby Atmos mark: %v", err))
		}
		dolbyAtmos.svg = s
	})
	return dolbyAtmos.svg
}
