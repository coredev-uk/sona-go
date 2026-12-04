package theme

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Marks are logos that are not Lucide icons, each a single-colour SVG that
// takes the text colour like an icon: show one with
// ui.Icon(c, theme.DolbyAtmos()).FontSize(h), which sets its height. They
// are trademarks: icons/README.md says where each comes from and under what
// terms.
var (
	dolbyAtmos         = &mark{file: "icons/marks/dolby-atmos.svg"}
	dolbyDoubleD       = &mark{file: "icons/marks/dolby-double-d.svg"}
	appleDigitalMaster = &mark{file: "icons/marks/apple-digital-master.svg"}
)

// DolbyAtmos is the Dolby Atmos wordmark (the double-D and "Atmos"), about 7
// times as wide as it is high.
func DolbyAtmos() *ui.SVG { return dolbyAtmos.svg() }

// DolbyDoubleD is Dolby's double-D symbol alone, about 1.4 times as wide as
// it is high.
func DolbyDoubleD() *ui.SVG { return dolbyDoubleD.svg() }

// AppleDigitalMaster is Apple's Apple Digital Master badge (its symbol, then
// "Apple" over "Digital Master"), 4 times as wide as it is high.
func AppleDigitalMaster() *ui.SVG { return appleDigitalMaster.svg() }

// mark is one embedded mark, parsed on first use.
type mark struct {
	file   string
	once   sync.Once
	parsed *ui.SVG
}

func (m *mark) svg() *ui.SVG {
	m.once.Do(func() {
		data, err := iconFiles.ReadFile(m.file)
		if err != nil {
			panic(err) // embedded
		}
		s, err := ui.ParseSVG(data)
		if err != nil {
			panic(fmt.Sprintf("theme: mark %s: %v", m.file, err))
		}
		m.parsed = s
	})
	return m.parsed
}
