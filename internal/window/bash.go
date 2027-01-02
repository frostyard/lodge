package window

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

func (m *Main) bashAdditionsCard() {
	if m.snap.Bash == nil && m.snap.BashErr == nil {
		return
	}
	busy := m.jobs.Busy()
	frostui.Card().Key("bash-additions").Children(func() {
		frostui.CardHeader("Your Bash additions", "Places for your environment, functions and aliases in ~/.config/lodge-user/bash/", nil)
		switch {
		case m.snap.BashErr != nil:
			frostui.Body("Couldn't look at your Bash additions: " + m.snap.BashErr.Error()).Style(s.Wrap(true))
		case m.bashReview == nil:
			ui.Button("Show Bash startup lines").Disabled(busy).OnClick(func() {
				m.bashReview = m.snap.Bash
				m.changed()
			})
		default:
			offer := m.bashReview
			frostui.Body("Create the Bash files and add these lines to the end of ~/.bashrc?")
			frostui.Mono(offer.Text()).Style(s.Wrap(true)).Selectable()
			ui.Row().Style(s.Gap(frostui.SpaceM), s.Justify(s.End)).Children(func() {
				ui.Button("No, leave it alone").Disabled(busy).OnClick(func() {
					m.bashReview = nil
					m.changed()
				})
				const yes = "Yes, add files and lines"
				m.asks("append-bash-lines", frostui.PrimaryButton(yes).Disabled(busy), func() {
					m.bashReview = nil
					m.change(yes, "bash-additions", func(ctx context.Context) (*lodge.Result, error) {
						return m.eng.AddBashAdditions(ctx, offer)
					}, bashAdditionsSaid)
				})
			})
		}
	})
}
