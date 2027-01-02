package window

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/lodge"
)

func (m *Main) bashAdditionsCard() {
	state := m.snap.Bash
	if !state.CanPrepare && state.Offer == nil && m.snap.BashErr == nil {
		return
	}
	busy := m.jobs.Busy()
	frostui.Card().Key("bash-additions").Children(func() {
		frostui.CardHeader("Your Bash additions", "Places for your environment, functions and aliases in ~/.config/lodge-user/bash/", nil)
		switch {
		case m.snap.BashErr != nil:
			frostui.Body("Couldn't look at your Bash additions: " + m.snap.BashErr.Error()).Style(s.Wrap(true))
		case state.CanPrepare:
			m.asks("prepare-bash-files", ui.Button("Prepare Bash files").Disabled(busy), func() {
				m.change("Prepare Bash files", "bash-additions", m.eng.PrepareBashFiles, func(*lodge.Result) string {
					return "No startup lines were added."
				})
			})
		case m.bashReview == nil:
			ui.Button("Show Bash startup lines").Disabled(busy).OnClick(func() {
				m.bashReview = state.Offer
				m.changed()
			})
		default:
			offer := m.bashReview
			frostui.Body("Add these lines to the end of ~/.bashrc?")
			frostui.Mono(offer.Text()).Style(s.Wrap(true)).Selectable()
			ui.Row().Style(s.Gap(frostui.SpaceM), s.Justify(s.End)).Children(func() {
				m.asks("decline-bash-lines", ui.Button("No, leave it alone").Disabled(busy), func() { m.answerBash(offer, false) })
				m.asks("append-bash-lines", frostui.PrimaryButton("Yes, add these lines").Disabled(busy), func() { m.answerBash(offer, true) })
			})
		}
	})
}

func (m *Main) answerBash(offer *lodge.BashOffer, yes bool) {
	m.bashReview = nil
	title := "No, leave it alone"
	if yes {
		title = "Yes, add these lines"
	}
	m.change(title, "bash-additions", func(context.Context) (*lodge.Result, error) {
		return m.eng.AnswerBashAdditions(offer, yes)
	}, func(res *lodge.Result) string {
		switch {
		case res.DryRun && yes:
			return "Would append the lines to ~/.bashrc."
		case yes:
			return "Added the lines to ~/.bashrc. Open a new Bash shell to load your additions."
		default:
			return "Left ~/.bashrc unchanged. To reconsider, use Show Bash startup lines."
		}
	})
}
