package rules

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	diskHeaderRE = regexp.MustCompile(`^/dev/(disk[0-9]+)\s+\(([^)]*)\)\s*:\s*$`)
	diskSizeRE   = regexp.MustCompile(`^\*?([0-9]+(?:\.[0-9]+)?)$`)
)

// ParseBlankInternalPhysicalDisk returns the sole internal physical whole disk
// that diskutil list identifies as >= 30 GB and containing only a GUID partition
// scheme row. It deliberately rejects unreadable, partitioned, undersized, and
// ambiguous listings; callers must pause rather than guess.
func ParseBlankInternalPhysicalDisk(text string) (string, bool) {
	type section struct {
		id           string
		internal     bool
		physical     bool
		capacityGB   float64
		seenWholeRow bool
		blankScheme  bool
		partitioned  bool
	}

	var sections []section
	current := -1
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "\r"))
		if m := diskHeaderRE.FindStringSubmatch(line); m != nil {
			flags := strings.ToLower(m[2])
			sections = append(sections, section{
				id:       m[1],
				internal: hasDiskutilFlag(flags, "internal"),
				physical: hasDiskutilFlag(flags, "physical"),
			})
			current = len(sections) - 1
			continue
		}
		if current < 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasSuffix(fields[0], ":") {
			continue
		}
		rowIndex, err := strconv.Atoi(strings.TrimSuffix(fields[0], ":"))
		if err != nil {
			continue
		}
		if rowIndex > 0 {
			// Any numbered child row means the disk is not blank, even if OCR
			// mangled its size or identifier columns.
			sections[current].partitioned = true
			continue
		}
		if rowIndex != 0 || len(fields) < 4 {
			continue
		}
		// A diskutil row ends in its whole-disk or slice identifier. Requiring
		// that identifier prevents OCR fragments from being interpreted as a row.
		last := fields[len(fields)-1]
		if last != sections[current].id && !strings.HasPrefix(last, sections[current].id+"s") {
			continue
		}
		sizeAt := -1
		for i := 1; i+2 < len(fields); i++ {
			if diskSizeRE.MatchString(fields[i]) && isDiskutilSizeUnit(fields[i+1]) {
				sizeAt = i
				break
			}
		}
		if sizeAt < 0 {
			continue
		}
		if rowIndex == 0 && last == sections[current].id {
			value, _ := strconv.ParseFloat(strings.TrimPrefix(fields[sizeAt], "*"), 64)
			sections[current].capacityGB = diskutilSizeGB(value, fields[sizeAt+1])
			sections[current].seenWholeRow = true
			sections[current].blankScheme = sizeAt == 2 && strings.EqualFold(fields[1], "GUID_partition_scheme")
		} else if rowIndex > 0 {
			sections[current].partitioned = true
		}
	}

	var eligible []section
	for _, s := range sections {
		if s.internal && s.physical && s.seenWholeRow && s.capacityGB >= 30 {
			eligible = append(eligible, s)
		}
	}
	if len(eligible) != 1 {
		return "", false
	}
	s := eligible[0]
	if s.partitioned || !s.blankScheme {
		return "", false
	}
	return s.id, true
}

func hasDiskutilFlag(flags, wanted string) bool {
	for _, flag := range strings.Split(flags, ",") {
		if strings.TrimSpace(flag) == wanted {
			return true
		}
	}
	return false
}

func isDiskutilSizeUnit(unit string) bool {
	switch strings.ToUpper(unit) {
	case "B", "BYTE", "BYTES", "KB", "MB", "GB", "TB":
		return true
	default:
		return false
	}
}

func diskutilSizeGB(value float64, unit string) float64 {
	switch strings.ToUpper(unit) {
	case "B", "BYTE", "BYTES":
		return value / 1_000_000_000
	case "KB":
		return value / 1_000_000
	case "MB":
		return value / 1_000
	case "TB":
		return value * 1_000
	default:
		return value
	}
}
