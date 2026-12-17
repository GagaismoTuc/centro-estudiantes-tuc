// Package notes prepares Student center Notes from Word templates.
package notes

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type Fields map[string]string

// SystemFields includes vacant positions so they cannot be supplied as free fields.
func SystemFields(school string, positions map[string]string) Fields {
	fields := Fields{
		"escuela": school, "centro": "Centro de Estudiantes de " + school,
		"fecha": "", "numero": "", "destinatario": "", "asunto": "",
	}
	signers := make(map[string]string)
	for position, holder := range positions {
		key := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Mn, r) {
				return -1
			}
			return unicode.ToLower(r)
		}, norm.NFD.String(position))
		key = strings.Join(strings.Fields(key), "_")
		if _, reserved := fields[key]; reserved {
			continue
		}
		if _, ambiguous := signers[key]; ambiguous {
			holder = ""
		}
		signers[key] = holder
	}
	for key, holder := range signers {
		fields[key] = holder
	}
	return fields
}

func (f Fields) Classify(names []string) (system, free []string) {
	system, free = []string{}, []string{}
	for _, name := range names {
		if _, ok := f[name]; ok {
			system = append(system, name)
		} else {
			free = append(free, name)
		}
	}
	return system, free
}

// SetIssue uses the same local calendar date as the numbering transaction.
func (f Fields) SetIssue(localDate time.Time, number int, recipient, subject string) {
	months := [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio",
		"julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
	year, month, day := localDate.Date()
	f["fecha"] = fmt.Sprintf("%d de %s de %d", day, months[month-1], year)
	f["numero"] = fmt.Sprintf("%d/%d", number, year)
	f["destinatario"] = recipient
	f["asunto"] = subject
}
