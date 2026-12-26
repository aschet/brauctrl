// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package protocol

// CmdDeleteAllRecipes is the command that clears the device's recipe memory.
func CmdDeleteAllRecipes() string { return "$d=A" }

// CmdWriteRecipe is the command that writes one recipe line.
func CmdWriteRecipe(line string) string { return "$rz=" + line }

// Registration states of the device menu (docs/DEVICE-PROTOCOL.md, section 4.3).
const stateRegistration = 8901

// BuildAnswerBody returns the body of the HTTP answer; words are additional keywords for the device
// (see AnswerWords).
func BuildAnswerBody(command string, words ...string) string {
	if command != "" {
		command += "\r\n"
	}
	for _, w := range words {
		command += w + "\r\n"
	}
	return "Start\r\n" + command + "OK\r\nDone\r\n"
}

// AnswerWords returns the extra keywords the device expects in the answer to msg. In the registration
// menu (state 8901) the device sends a normal bm_stat and advances to the e-mail entry (8902) only if the
// answer contains "Code"; without it a device that was never registered cannot enable the cloud mode.
// "OK" (needed in state 8920 to complete the registration) is part of every answer anyway.
func AnswerWords(msg *DeviceMessage) []string {
	if msg == nil || msg.Type != "bm_stat" {
		return nil
	}
	st := ParseStatus(msg.Payload)
	if st != nil && st.Code != nil && *st.Code == stateRegistration {
		return []string{"Code"}
	}
	return nil
}
