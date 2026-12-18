package main

import (
	"sort"
	"strings"
	"time"
)

// Work on playback events only. Preserve the original editor and export timeline.
func spaceRepeats(s Score, speed int) Score {
	var last [256]time.Duration
	var release [256]int
	gap := 30 * time.Millisecond * time.Duration(speed) / 100
	var extra []Event
	for i, v := range s.Events {
		for j := range v.Key {
			k := v.Key[j]
			if !v.Down {
				release[k] = i + 1
				continue
			}
			if n := release[k]; n != 0 {
				off := s.Events[n-1]
				// For very fast notes share available time between sound and silence.
				at := v.At - min(gap, (v.At-last[k])/2)
				if at < off.At {
					if len(extra) == 0 {
						s.Events = append([]Event(nil), s.Events...)
					}
					s.Events[n-1].Key = strings.ReplaceAll(off.Key, string(k), "")
					extra = append(extra, Event{at, string(k), false})
				}
				release[k] = 0
			}
			last[k] = v.At
		}
	}
	if len(extra) > 0 {
		dst := s.Events[:0]
		for _, v := range s.Events {
			if v.Key != "" {
				dst = append(dst, v)
			}
		}
		s.Events = append(dst, extra...)
		sort.SliceStable(s.Events, func(i, j int) bool { return s.Events[i].At < s.Events[j].At })
	}
	return s
}
