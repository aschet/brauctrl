// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package protocol

import (
	"brauctrl/internal/i18n"
)

// Screen / state codes (bm_stat field 3) -> texts and alarm classification.
// Texts are English (the original language); they are translated by whoever shows them.
// Source: the firmware (state machine of 1.1.31, see docs/DEVICE-PROTOCOL.md).
// Texts follow the device's own screen texts; entries marked Guess have no screen text of their own in the
// firmware (waiting states, preparation steps or menus whose texts could not be tied to the code).

// stateDef is one row of the state table.
type stateDef struct {
	Text   string
	Alarm  string
	Prompt bool
	Timed  bool
	Guess  bool
}

// states maps the device's state codes to their meaning.
var states = map[int]stateDef{
	0:    {Text: i18n.N("Transition")},
	101:  {Text: i18n.N("Main menu")},
	2000: {Text: i18n.N("Recipe")},
	2002: {Text: i18n.N("Recipe")},
	2015: {Text: i18n.N("Recipe selection")},
	2030: {Text: i18n.N("Automatic: confirm start (water filled in?)"), Prompt: true},
	2100: {Text: i18n.N("Choose delayed start")},
	2101: {Text: i18n.N("Choose delayed start")},
	2110: {Text: i18n.N("Choose delayed start")},
	2111: {Text: i18n.N("Choose delayed start")},
	2120: {Text: i18n.N("Waiting for delayed start")},
	2200: {Text: i18n.N("Venting the pump")},
	2300: {Text: i18n.N("Venting the pump")},
	2301: {Text: i18n.N("Venting the pump")},
	2310: {Text: i18n.N("Pump pause")},
	2400: {Text: i18n.N("Heating up")},
	2410: {Text: i18n.N("Heating to mash-in temperature")},
	2500: {Text: i18n.N("Mash-in temperature reached – add malt"), Alarm: "mash_in"},
	2501: {Text: i18n.N("Mash-in temperature reached – add malt"), Alarm: "mash_in"},
	2510: {Text: i18n.N("Mash-in temperature reached – add malt"), Alarm: "mash_in"},
	2600: {Text: i18n.N("Add malt"), Prompt: true},
	2601: {Text: i18n.N("Add malt"), Prompt: true},
	2610: {Text: i18n.N("Add malt"), Prompt: true},
	2700: {Text: i18n.N("Malt added? Please confirm"), Prompt: true},
	2701: {Text: i18n.N("Malt added? Please confirm"), Prompt: true},
	2705: {Text: i18n.N("Malt added? Please confirm"), Prompt: true},
	2750: {Text: i18n.N("Delayed start of the mash")},
	2751: {Text: i18n.N("Delayed start of the mash")},
	2752: {Text: i18n.N("Waiting for delayed start")},
	2755: {Text: i18n.N("Delayed start of the mash")},
	2760: {Text: i18n.N("Delayed start of the mash")},
	2800: {Text: i18n.N("Changing to the next rest")},
	2801: {Text: i18n.N("Pump pause during the rest")},
	2810: {Text: i18n.N("Heating to the next rest")},
	2820: {Text: i18n.N("Rest"), Timed: true},
	2822: {Text: i18n.N("Rest: changing the time"), Timed: true},
	2825: {Text: i18n.N("Rest: changing the time"), Timed: true},
	2826: {Text: i18n.N("Rest: changing the time"), Timed: true},
	2828: {Text: i18n.N("Rest: changing the time"), Timed: true},
	2910: {Text: i18n.N("Mashing finished"), Alarm: "rest_end"},
	2900: {Text: i18n.N("Mashing finished"), Alarm: "rest_end"},
	2901: {Text: i18n.N("Mashing finished"), Alarm: "rest_end"},
	2920: {Text: i18n.N("Remove the malt pipe"), Prompt: true},
	2930: {Text: i18n.N("Remove the malt pipe"), Prompt: true},
	2950: {Text: i18n.N("Start the hop boil?"), Prompt: true},
	2960: {Text: i18n.N("Start the hop boil?"), Prompt: true},
	3000: {Text: i18n.N("Heating to the boil")},
	3001: {Text: i18n.N("Heating to the boil")},
	3010: {Text: i18n.N("Heating to the boil")},
	3070: {Text: i18n.N("Wort boiling"), Timed: true},
	3021: {Text: i18n.N("Boil: changing the target temperature")},
	3022: {Text: i18n.N("Boil: changing the target temperature")},
	3040: {Text: i18n.N("Boil: changing the target temperature")},
	3031: {Text: i18n.N("Boil: changing the time"), Timed: true},
	3032: {Text: i18n.N("Boil: changing the time"), Timed: true},
	3050: {Text: i18n.N("Boil: changing the time"), Timed: true},
	3060: {Text: i18n.N("Boil: changing the time"), Timed: true},
	3075: {Text: i18n.N("Add hops"), Alarm: "hop", Timed: true},
	3085: {Text: i18n.N("Hop addition confirmed"), Timed: true},
	3080: {Text: i18n.N("Add hops"), Alarm: "hop", Timed: true},
	3400: {Text: i18n.N("Brew finished"), Alarm: "finished"},
	3401: {Text: i18n.N("Brew finished"), Alarm: "finished"},
	3450: {Text: i18n.N("Brew finished"), Alarm: "finished"},
	3500: {Text: i18n.N("Now whirlpool, then cooling, then fermenting"), Prompt: true},
	3501: {Text: i18n.N("Now whirlpool, then cooling, then fermenting"), Prompt: true},
	3510: {Text: i18n.N("Now whirlpool, then cooling, then fermenting"), Prompt: true},
	3600: {Text: i18n.N("Brew finished")},
	3601: {Text: i18n.N("Brew finished")},
	3610: {Text: i18n.N("Brew finished")},
	4000: {Text: i18n.N("Manual mode")},
	4001: {Text: i18n.N("Manual mode")},
	4002: {Text: i18n.N("Manual mode")},
	4006: {Text: i18n.N("Manual mode")},
	4007: {Text: i18n.N("Manual mode: change target temperature")},
	6000: {Text: i18n.N("Recipe menu")},
	6010: {Text: i18n.N("Submenu"), Guess: true},
	6110: {Text: i18n.N("Recipe: new / edit")},
	6130: {Text: i18n.N("Recipe: delete")},
	8000: {Text: i18n.N("Settings")},
	8005: {Text: i18n.N("Settings")},
	8106: {Text: i18n.N("Settings: language")},
	8500: {Text: i18n.N("Settings: set R1")},
	8806: {Text: i18n.N("Settings: boil control")},
	8101: {Text: i18n.N("Settings")},
	8706: {Text: i18n.N("Settings")},
}
