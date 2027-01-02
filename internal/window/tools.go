package window

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

// installerChoices are the answers of the form's "who installs it": the
// first leaves the choice to the engine (ADR-0005).
var installerChoices = []struct{ label, with string }{
	{"Lodge chooses", ""},
	{"Homebrew", lodge.Brew},
	{"mise", lodge.Mise},
}

// Install puts a tool in the setup, which installs it.
func (m *Main) Install(tool string, opts lodge.InstallOptions) {
	m.change("Install "+tool, "tool:"+tool,
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.Install(ctx, tool, opts) }, installSaid(tool))
}

// RemoveTool takes a tool out of the setup without uninstalling it.
func (m *Main) RemoveTool(tool string) {
	m.change("Remove "+tool+" from your setup", "tool:"+tool,
		func(ctx context.Context) (*lodge.Result, error) { return m.eng.Remove(ctx, tool) }, removeSaid(tool))
}

// Keep puts a tool in the setup with the installer that holds it.
func (m *Main) Keep(t lodge.InstalledTool) {
	m.change("Keep "+t.Name+" in your setup", "tool:"+t.Name,
		func(ctx context.Context) (*lodge.Result, error) {
			return m.eng.AddTool(ctx, t.Name, lodge.AddOptions{With: t.Installer})
		}, keepSaid(t.Name))
}

// InstallTyped installs the tool that the form names.
func (m *Main) InstallTyped() {
	name := strings.TrimSpace(m.forms.tool.Peek())
	if name == "" {
		return
	}
	opts := lodge.InstallOptions{Version: strings.TrimSpace(m.forms.toolVersion.Peek())}
	if i := m.forms.toolWith.Peek(); i >= 0 && i < len(installerChoices) {
		opts.With = installerChoices[i].with
	}
	m.Install(name, opts)
}

// toolMatches says whether a tool's name or description holds every word
// of the filter.
func toolMatches(filter string, t lodge.CatalogTool) bool {
	hay := strings.ToLower(t.Name + " " + t.About)
	for _, word := range strings.Fields(strings.ToLower(filter)) {
		if !strings.Contains(hay, word) {
			return false
		}
	}
	return true
}

// adds says what a catalog tool brings besides the program.
func adds(t lodge.CatalogTool) string {
	var parts []string
	if t.Shell {
		parts = append(parts, "lines for your shell")
	}
	if len(t.Keys) > 0 {
		keys := "the keys "
		if len(t.Keys) == 1 {
			keys = "the key "
		}
		if t.KeysConditional {
			keys = "possible keys: "
		}
		parts = append(parts, keys+strings.Join(t.Keys, ", "))
	}
	if t.Git {
		parts = append(parts, "Git settings")
	}
	if t.Settings != "" {
		parts = append(parts, "a settings file, "+inHome(t.Settings))
	}
	if len(parts) == 0 {
		return ""
	}
	return "Comes with " + strings.Join(parts, "; ") + "."
}

// otherTools are the tools of the setup that the catalog does not have.
func otherTools(st *lodge.Status, catalog []lodge.CatalogTool) []lodge.SetupTool {
	known := map[string]bool{}
	for _, t := range catalog {
		known[t.Name] = true
	}
	var out []lodge.SetupTool
	for _, t := range st.Tools {
		if !known[t.Name] {
			out = append(out, t)
		}
	}
	return out
}

// toolsPage draws Tools: the catalog with a switch for each tool, the
// setup's other tools, a form for Homebrew core formulae and tools from the
// mise registry, and the
// tools that this computer has outside the setup.
func (m *Main) toolsPage() {
	st := m.snap.Status
	subtitle := "The tools of your setup, and the ones Lodge knows"
	if st != nil {
		subtitle = count(len(st.Tools), "tool") + " in your setup"
	}
	frostui.PageHeader("Tools", subtitle, func() {
		if st != nil {
			ui.SearchField(m.forms.toolFilter).Placeholder("Find a tool").Label("Find a tool").Style(s.Width(260))
		}
	})
	if !m.ready("You choose tools in a setup.") {
		return
	}
	busy := m.jobs.Busy()
	if st.MiseMissing {
		frostui.Card().Children(func() {
			frostui.Body("mise is not installed. " + lodge.MiseInstallAdvice).Style(s.Wrap(true)).Selectable()
		})
	}
	missing := map[string]bool{}
	for _, t := range st.NotInstalled {
		missing[t.Name] = true
	}
	ui.Dynamic(func() {
		filter := m.forms.toolFilter.Get()
		shown := 0
		for _, g := range lodge.Groups() {
			var tools []lodge.CatalogTool
			in := 0
			for _, t := range m.snap.Catalog {
				if t.Group != g.ID || !toolMatches(filter, t) {
					continue
				}
				tools = append(tools, t)
				if t.InSetup {
					in++
				}
			}
			if len(tools) == 0 {
				continue
			}
			shown += len(tools)
			frostui.SectionHeader(frostui.SectionHead{Title: g.Title, Aside: fmt.Sprintf("%d of %d in your setup", in, len(tools))})
			frostui.Card().Key("group-" + g.ID).Children(func() {
				for i, t := range tools {
					if i > 0 {
						frostui.RowDivider()
					}
					m.catalogRow(t, missing[t.Name], st.MiseMissing, busy)
				}
			})
		}
		if shown == 0 {
			frostui.Card().Children(func() {
				frostui.Empty("edit-find", "The catalog has no such tool",
					"Homebrew or mise may have it: install it by its name below.")
			})
		}
	})

	if others := otherTools(st, m.snap.Catalog); len(others) > 0 {
		frostui.SectionHeader(frostui.SectionHead{Title: "Outside the catalog", Note: "In your setup, without settings of Lodge's"})
		frostui.Card().Key("outside").Children(func() {
			for i, t := range others {
				if i > 0 {
					frostui.RowDivider()
				}
				ui.Row().Key(t.Name).Style(s.Gap(frostui.SpaceM), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2)).Children(func() {
						frostui.Strong(t.Name)
						frostui.Caption(installerName(t.Installer) + " installs it" + atVersion(&t))
						if missing[t.Name] {
							frostui.Toned(notInstalledNote(t.Installer, m.snap.Status.MiseMissing), frostui.Warning)
						}
					})
					m.asks("remove:"+t.Name, ui.Button("Remove").Label("Remove "+t.Name+" from your setup").Disabled(busy), func() { m.RemoveTool(t.Name) })
				})
			}
		})
	}

	frostui.SectionHeader(frostui.SectionHead{Title: "Any other tool", Note: "Use a Homebrew core formula or a name from the mise registry"})
	frostui.Card().Key("typed").Children(func() {
		ui.Row().Style(s.Gap(frostui.SpaceM), s.Align(s.End), s.Wrap(true)).Children(func() {
			field("Name", 220, func() {
				ui.TextInput(m.forms.tool).Placeholder("htop").OnSubmit(m.as("install", m.InstallTyped)).Label("The tool's name")
			})
			field("Who installs it", 0, func() {
				labels := make([]string, len(installerChoices))
				for i, c := range installerChoices {
					labels[i] = c.label
				}
				ui.Segmented(m.forms.toolWith, labels...).Label("Who installs it")
			})
			field("Version, for mise", 140, func() {
				ui.TextInput(m.forms.toolVersion).Placeholder("latest").OnSubmit(m.as("install", m.InstallTyped)).Label("The version that mise installs")
			})
			ui.Spacer()
			m.asks("install", frostui.PrimaryButton("Install it").Disabled(func() bool {
				return busy || strings.TrimSpace(m.forms.tool.Get()) == ""
			}), m.InstallTyped)
		})
		frostui.Caption("Lodge asks Homebrew and mise for the name. It chooses mise for a language, Homebrew for another tool if it has a formula, and mise for the rest. For a tool that is in your setup, this changes who installs it or its version.").Style(s.Wrap(true))
	})

	if len(st.NotInSetup) > 0 {
		frostui.DisclosureCard(m.forms.others, frostui.Disclosure{
			Icon:     "drive-harddisk",
			Title:    count(len(st.NotInSetup), "more tool") + " on this computer",
			Subtitle: "Homebrew or mise holds them, and your setup does not. Your other computers do not get them.",
			Body: func() {
				for i, t := range st.NotInSetup {
					if i > 0 {
						frostui.RowDivider()
					}
					ui.Row().Key(t.Installer+":"+t.Name).Style(s.Gap(frostui.SpaceM), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2)).Children(func() {
							frostui.Strong(t.Name)
							who := installerName(t.Installer)
							if t.Version != "" {
								who += ", version " + t.Version
							}
							frostui.Caption(who)
						})
						if t.Keepable {
							m.asks("keep:"+t.Name, ui.Button("Keep in your setup").Label("Keep "+t.Name+" in your setup").Disabled(busy), func() { m.Keep(t) })
						} else {
							frostui.Caption("Lodge does not keep a tool by this kind of name")
						}
					})
				}
			},
		})
	}
}

// field draws a labelled control of a form. A width of 0 takes what the
// control needs.
func field(label string, width float32, control func()) {
	col := ui.Column().Style(s.Gap(frostui.SpaceXS))
	if width > 0 {
		col.Style(s.Width(width))
	}
	col.Children(func() {
		frostui.Caption(label)
		control()
	})
}

// switchLabel names a tool's switch for a screen reader.
func switchLabel(tool string) string { return tool + " in your setup" }

// catalogRow draws one tool of the catalog with its switch.
func (m *Main) catalogRow(t lodge.CatalogTool, notInstalled, miseMissing, busy bool) {
	m.where("tool:"+t.Name, ui.Row().Key(t.Name)).Style(s.Gap(frostui.SpaceM), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(frostui.SpaceS), s.Align(s.Center)).Children(func() {
				frostui.Strong(t.Name)
				frostui.Pill(installerName(t.Installer), frostui.Neutral)
				if t.Starter {
					frostui.Pill("Starter", frostui.Accent)
				}
			})
			frostui.Body(t.About).Style(s.Wrap(true))
			if more := adds(t); more != "" {
				frostui.Caption(more).Style(s.Wrap(true))
			}
			if t.InSetup && notInstalled {
				frostui.Toned(notInstalledNote(t.Installer, miseMissing), frostui.Warning)
			}
		})
		// The switch shows what the setup has. A flip asks for the change
		// and goes back: the page draws the new state when the engine
		// says it.
		on := ui.NewSignal(t.InSetup)
		ui.Switch(on, "").Label(switchLabel(t.Name)).Disabled(busy).OnChange(m.as("tool:"+t.Name, func() {
			want := on.Peek()
			on.Set(t.InSetup)
			if want == t.InSetup {
				return
			}
			if want {
				m.Install(t.Name, lodge.InstallOptions{})
			} else {
				m.RemoveTool(t.Name)
			}
		}))
	})
}

func notInstalledNote(installer string, miseMissing bool) string {
	if installer == lodge.Mise && miseMissing {
		return "Not installed on this computer: mise is missing."
	}
	return "Not installed on this computer. Home brings it in line."
}

// ready draws what a page shows instead of its content while the window
// has no answer, and reports whether the page can draw: the first look is
// still running, the engine gave an error, or this computer has no setup.
// without says why the page needs a setup.
func (m *Main) ready(without string) bool {
	switch {
	case !m.snap.Loaded:
		frostui.Card().Children(func() { frostui.Loading("Looking at this computer") })
	case m.snap.Err != nil:
		m.readProblem(m.snap.Err)
	case !m.snap.HasSetup || m.snap.Status == nil:
		frostui.Card().Children(func() {
			frostui.Empty("go-home", "There is no setup here yet", without+" Home starts one, or brings yours to this computer.")
			ui.Row().Style(s.Justify(s.Center)).Children(func() {
				ui.Button("Go to Home").OnClick(func() { m.shell.Select(homeID) })
			})
		})
	default:
		return true
	}
	return false
}
