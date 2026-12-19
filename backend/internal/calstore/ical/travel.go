// @file travel.go
// @description Travel time before an event: X-HARBOUR-TRAVEL (minutes) is the truth Harbour writes; Apple Calendar's X-APPLE-TRAVEL-DURATION (an ISO duration such as PT30M) is read when ours is absent, and kept in step when one is already there, so a phone and the web never disagree about how long the trip takes. Unknown parameters on either line survive, because only the value is rewritten.
// Used by: read.go (the event model) and apply.go (the travel field).
package ical

import (
	"strconv"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/props"
)

// PropAppleTravel is the duration Apple Calendar writes for "Travel Time".
const PropAppleTravel = "X-APPLE-TRAVEL-DURATION"

// maxTravel is the longest travel time kept: a day.
const maxTravel = 24 * 60

// travelOf reads the travel minutes of a component: ours, else Apple's; 0 for none or a value that makes no sense.
func travelOf(c *contentline.Component) int {
	if l := c.Get(props.PropTravel); l != nil {
		if n, err := strconv.Atoi(strings.TrimSpace(l.Value)); err == nil && n > 0 && n <= maxTravel {
			return n
		}
		return 0
	}
	if l := c.Get(PropAppleTravel); l != nil {
		if neg, days, d, ok := parseDur(l.Value); ok && !neg {
			if m := days*1440 + int(d/time.Minute); m > 0 && m <= maxTravel {
				return m
			}
		}
	}
	return 0
}

// setTravel writes the minutes (removing the line for 0), and rewrites Apple's line when the event already has one.
func setTravel(c *contentline.Component, minutes int) {
	if minutes <= 0 {
		setRaw(c, props.PropTravel, "")
		setRaw(c, PropAppleTravel, "")
		return
	}
	setRaw(c, props.PropTravel, strconv.Itoa(minutes))
	if c.Get(PropAppleTravel) != nil {
		setRaw(c, PropAppleTravel, formatDur(time.Duration(minutes)*time.Minute))
	}
}
