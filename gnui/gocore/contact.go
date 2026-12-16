package gocore

import (
	"strings"

	"zapfast/abi"
)

// ContactCard builds a vCard 3.0 from the two fields the user confirmed.
// check has rejected line breaks and non-numeric phone parameters.
func ContactCard(c *abi.CommandSendContact) string {
	name := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`).Replace(string(c.Name))
	phone := string(c.Phone)
	return "BEGIN:VCARD\r\nVERSION:3.0\r\nN:;;;;\r\nFN:" + name +
		"\r\nTEL;TYPE=CELL;waid=" + phone + ":+" + phone + "\r\nEND:VCARD\r\n"
}
