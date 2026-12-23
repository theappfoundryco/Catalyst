package cli

import (
	"strconv"
	"strings"
	"time"

	"github.com/theappfoundryco/catalyst/internal/kit"
	"github.com/theappfoundryco/catalyst/internal/session"
	"github.com/theappfoundryco/catalyst/internal/ui"
)

// homeTab is where Catalyst opens: a calm look at the machine, not a menu. It names what is true in plain words and
// leaves the work to the other tabs. Nothing here is red or asks anything; one line points to Health when it matters.
// On a Mac with the desktop Kit installed, its row shows or hides Kit on the edge of the screen,
// and in winter a second one switches the snow and the snowman.
func (a *App) homeTab() session.Tab {
	info := func(name, value string) session.Item {
		return session.Item{Name: name, Help: value, Info: true, Disabled: true}
	}
	var items []session.Item
	if v, ok := a.E.HomeVolume(); ok && v.Size > 0 {
		items = append(items, info("Space", ui.Size(v.Free)+" free of "+ui.Size(v.Size)))
	}
	if p, ok := a.E.Pressure(); ok {
		words := map[string]string{
			"normal":   "comfortable",
			"warning":  "working hard. Reclaim, in Health, can help",
			"critical": "running short. Reclaim, in Health, can help",
		}
		if w, ok := words[p]; ok {
			items = append(items, info("Memory", w))
		}
	}
	h := a.Store.History()
	if len(h) == 0 {
		items = append(items, info("Health", "no checkup yet. Doctor takes about a minute"))
	} else {
		last := h[len(h)-1]
		when := "checked " + whenSaid(last.Date, a.E.Now())
		if a.E.Now().Sub(last.Date) > 7*24*time.Hour {
			when = "checked " + ui.Ago(last.Date, a.E.Now()) + ", so Doctor may see more now"
		}
		items = append(items, info("Health", strconv.Itoa(last.Score)+", "+when))
	}
	if s, ok := a.Store.LastSweep(); ok && s.Bytes > 0 {
		items = append(items, info("Free up", "about "+ui.Size(s.Bytes)+" of old build files"))
	}
	// Snow falls here in its season. Where there is a desktop Kit that plays the winter scene, its switch covers both.
	winter := kit.Winter(a.E.Now())
	scene := winter && a.deskWinter() != ""
	snow := winter && (!scene || a.winterOn())
	switch a.deskState() {
	case "shown":
		items = append(items, session.Item{Name: "Kit", Help: "on the edge of your screen. ⏎ hides it", Args: []string{"config", "set", "desktop", "off"}, Gap: true})
		if scene { // only in its season, and only with Kit there to play it
			if snow {
				items = append(items, session.Item{Name: "Winter", Help: "snow and a snowman. ⏎ turns it off", Args: []string{"config", "set", "winter", "off"}})
			} else {
				items = append(items, session.Item{Name: "Winter", Help: "just the hat, no snow. ⏎ turns it on", Args: []string{"config", "set", "winter", "on"}})
			}
		}
	case "hidden":
		items = append(items, session.Item{Name: "Kit", Help: "can sit on the edge of your screen. ⏎ shows it", Args: []string{"config", "set", "desktop", "on"}, Gap: true})
	}
	return session.Tab{Name: "Home", Items: items, Snow: snow}
}

// homeVerdict is the one line beside Kit that says how the machine is, kindly. The details are on Home and in Health.
func homeVerdict(machine string, score, critical, issues int, checked bool) string {
	say := func(s string) string { return strings.Replace(s, "Your Mac", machine, 1) }
	switch {
	case !checked:
		return "Welcome. Have a look around."
	case critical > 0:
		return say("Your Mac could use a little care.")
	case issues == 1:
		return say("Your Mac is doing well. One thing to look at.")
	case issues > 1:
		return say("Your Mac is doing well. A few things to look at.")
	case score >= 80:
		return say("Your Mac is in good shape.")
	}
	return say("Your Mac is doing fine.")
}
