package settings

import (
	"context"
	"math"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// keyStorageUsage is the storage query (keys.storage).
var keyStorageUsage = store.Key{"storage"}

// artChoices are the artwork cache limits offered, in MiB.
var artChoices = []int{256, 512, 1024, 2048, 4096}

// storageAPI is what the section asks of StorageService.
type storageAPI interface {
	Usage(ctx context.Context) (services.StorageUsage, error)
	Clear(ctx context.Context) (services.ClearResult, error)
	Compact(ctx context.Context) (int64, error)
}

// storageSvc returns the StorageService, or the fake a test put in.
func (s *settings) storageSvc() storageAPI {
	if o := stateOf[storageAPI](s, "seam:storage"); *o != nil {
		return *o
	}
	return services.Service[services.StorageService](s.env.Core)
}

// storageState is what outlives the section: the calls in flight, and
// whether the follow of settings:changed is set up.
type storageState struct {
	clearing, compacting *ui.Signal[bool]
	following            bool
}

func (s *settings) usage() store.Result[services.StorageUsage] {
	return store.Use(s.env.Queries, keyStorageUsage, func(ctx context.Context) (services.StorageUsage, error) {
		return s.storageSvc().Usage(ctx)
	})
}

// storage is Settings → Storage (Storage.tsx): what Sona keeps on this
// computer first, as figures (the artwork cache against its limit, the
// catalogue cache, the database), then the limit, clearing, compacting and
// the settings file.
func (s *settings) storage() {
	st := stateOf[storageState](s, "storage")
	if st.clearing == nil {
		st.clearing, st.compacting = ui.NewSignal(false), ui.NewSignal(false)
	}
	if !st.following {
		st.following = true
		// Go evicts down to a lower limit before the save returns, and its
		// settings:changed confirms the save: the usage is new then.
		store.On(s.env.Bus, services.EventSettingsChanged, func(config.Settings) {
			s.env.Queries.Invalidate(keyStorageUsage)
		})
	}
	usage := ui.NewMemoFunc(s.usage, nil)
	failed := func() error { return storageErr(s.cfg().Err, usage.Get().Err) }
	loaded := func() bool { return s.cfg().HasData && usage.Get().HasData && s.caps().HasData }
	ui.Show(func() bool { return failed() != nil }, func() {
		kit.ErrorBlock(i18n.T("Couldn't read Sona's storage"), failed, kit.ErrorBlockOpts{
			OnRetry:  func() { s.env.Queries.Invalidate(store.KeySettings, keyStorageUsage) },
			Retrying: func() bool { return s.cfg().Fetching || usage.Get().Fetching },
		})
	})
	ui.Show(func() bool { return failed() == nil && !loaded() }, func() { s.loading(4) })
	ui.Show(func() bool { return failed() == nil && loaded() }, func() { s.storageBody(st, usage) })
}

// storageBody is the section once the settings and the usage are there.
func (s *settings) storageBody(st *storageState, usage *ui.Memo[store.Result[services.StorageUsage]]) {
	u := func() services.StorageUsage { return usage.Get().Data }
	limit := func() int { return s.st().Storage.ArtCacheMiB }
	items := func() []kit.SelectItem {
		choices := artChoices
		if !storageHas(choices, limit()) {
			choices = append(append([]int(nil), artChoices...), limit())
			storageSort(choices)
		}
		items := make([]kit.SelectItem, len(choices))
		for i, n := range choices {
			items[i] = kit.SelectOption(strconv.Itoa(n), i18n.T("Up to {size}", "size", mibText(n)))
		}
		return items
	}
	artUsed := func() string { return i18n.FormatBytes(u().ArtworkBytes) }
	artLimit := func() string { return mibText(limit()) }
	share := func() float64 { return math.Min(1, float64(u().ArtworkBytes)/float64(int64(limit())<<20)) }

	s.stack(func() {
		s.group("storage-usage", i18n.T("On This Computer"), "", func() {
			s.line()
			ui.Row().Key("figures").Style(style.Width(style.Fill), style.Gap(24), style.Padding(rowPadY, 0, rowPadY, 0), style.Align(style.Start)).Children(func() {
				s.figure("art", i18n.T("Artwork cache"), artUsed, func() string { return i18n.T("of {artworkLimit}", "artworkLimit", artLimit()) }, func() {
					kit.ProgressBar(share, kit.ProgressOpts{
						A11yLabel: i18n.T("Artwork cache"), Width: 144,
						ValueText: func() string {
							return i18n.T("{artworkUsed} of {artworkLimit}", "artworkUsed", artUsed(), "artworkLimit", artLimit())
						},
					}).Style(style.Margin(6, 0, 0, 0))
				})
				s.figure("catalog", i18n.T("Catalogue cache"), func() string { return i18n.FormatBytes(u().CatalogBytes) }, nil, func() {
					theme.FiguresOf(func() string {
						return i18n.T("{catalogEntries, plural, one {# page} other {# pages}}", "catalogEntries", u().CatalogEntries)
					}, "meta").Style(style.TextColor(theme.C("ink-muted")))
				})
				s.figure("db", i18n.T("Library database"), func() string { return i18n.FormatBytes(u().DatabaseBytes) }, nil, func() {
					ui.Show(func() bool { return u().DatabaseFreeBytes > 0 }, func() {
						theme.FiguresOf(func() string {
							return i18n.T("{databaseFree} of it free space", "databaseFree", i18n.FormatBytes(u().DatabaseFreeBytes))
						}, "meta").Style(style.TextColor(theme.C("ink-muted")))
					})
				})
			})
		})
		s.group("storage-keeping", i18n.T("Limit and Cleanup"), "", func() {
			s.selectRow(rowOpts{
				ID: "art-cache", Title: i18n.T("Artwork cache"),
				Desc: i18n.T("Covers and backdrops kept on this computer so pages open without downloading them again. Above the limit, the artwork shown least recently is removed first."),
			}, func() string { return strconv.Itoa(limit()) }, items, false, func(v string) {
				n := atoiOr(v)
				s.save(func(x *config.Settings) { x.Storage.ArtCacheMiB = n })
			})
			s.clearRow(st)
			s.compactRow(st, u)
			s.settingsFile()
		})
	})
}

// figure is one figure of the usage line: what it is, its size (and of
// what, nil for nothing), and a line under it.
func (s *settings) figure(id, label string, value, of func() string, under func()) {
	ui.Column().Key("fig:"+id).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(4)).Children(func() {
		theme.Text(label, "meta").Style(style.TextColor(theme.C("ink-muted")))
		ui.Row().Key("v").Style(style.Align(style.End), style.Gap(4)).Children(func() {
			theme.FiguresOf(value, "title").Style(style.TextColor(theme.C("ink")))
			if of != nil {
				theme.FiguresOf(of, "secondary").Style(style.TextColor(theme.C("ink-muted")))
			}
		})
		under()
	})
}

func (s *settings) clearRow(st *storageState) {
	s.row(rowOpts{
		ID: "clear-cache", Title: i18n.T("Catalogue cache"),
		Desc: i18n.T("Apple Music pages kept so they open at once and while offline; expired pages are removed every few hours. Clearing it and the artwork cache keeps your library and settings."),
	}, func() ui.Element {
		label := func() string {
			if st.clearing.Get() {
				return i18n.T("Clearing…")
			}
			return i18n.T("Clear caches")
		}
		return kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: st.clearing}).OnClick(func() {
			st.clearing.Set(true)
			svc := s.storageSvc()
			go func() {
				r, err := svc.Clear(context.Background())
				s.env.Post(func() {
					st.clearing.Set(false)
					s.env.Queries.Invalidate(keyStorageUsage)
					if err != nil {
						kit.ToastErrorf(i18n.T("Couldn't clear the cache"), i18n.ErrorMessage(err))
						return
					}
					kit.ShowToast(kit.ToastSpec{Title: i18n.T(
						"Cleared {artwork} of artwork and {pages, plural, one {# cached page} other {# cached pages}}",
						"artwork", i18n.FormatBytes(r.ArtworkBytes), "pages", r.CatalogEntries)})
				})
			}()
		})
	})
}

func (s *settings) compactRow(st *storageState, u func() services.StorageUsage) {
	desc := func() string {
		if m := u().LastMaintenance; m > 0 {
			return i18n.T("Your synced library, history and the catalogue cache. Sona optimises it when it is idle and nothing is playing (last {lastMaintenance}).",
				"lastMaintenance", i18n.RelativeTime(stampTime(m), s.now()))
		}
		return i18n.T("Your synced library, history and the catalogue cache. Sona optimises it when it is idle and nothing is playing.")
	}
	s.row(rowOpts{ID: "compact", Title: i18n.T("Library database"), Desc: desc}, func() ui.Element {
		label := func() string {
			if st.compacting.Get() {
				return i18n.T("Compacting…")
			}
			return i18n.T("Compact now")
		}
		return kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: st.compacting}).OnClick(func() {
			st.compacting.Set(true)
			svc := s.storageSvc()
			go func() {
				freed, err := svc.Compact(context.Background())
				s.env.Post(func() {
					st.compacting.Set(false)
					s.env.Queries.Invalidate(keyStorageUsage)
					switch {
					case err != nil:
						kit.ToastErrorf(i18n.T("Couldn't compact the database"), i18n.ErrorMessage(err))
					case freed > 0:
						kit.ShowToast(kit.ToastSpec{Title: i18n.T("Gave back {size} to the disk", "size", i18n.FormatBytes(freed))})
					default:
						kit.ShowToast(kit.ToastSpec{Title: i18n.T("The database was already compact")})
					}
				})
			}()
		})
	})
}

// mibText is a size in MiB as "512 MB" or "2 GB".
func mibText(n int) string {
	if n >= 1024 {
		return i18n.T("{gb} GB", "gb", float64(n)/1024)
	}
	return i18n.T("{n} MB", "n", n)
}

func storageErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func storageHas(l []int, n int) bool {
	for _, x := range l {
		if x == n {
			return true
		}
	}
	return false
}

func storageSort(l []int) {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j] < l[j-1]; j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
}

func atoiOr(v string) int { n, _ := strconv.Atoi(v); return n }
