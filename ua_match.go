package knownbots

import "sort"

// buildUAIndex creates a byte-level index mapping the first character of a
// marker to the bots that carry it.
//
// The candidates of a byte are sorted by the descending length of their
// marker, so that the longest marker that matches at a position is the first
// one that is tried. Markers of the same length keep the order of the
// registry, which is the ascending name of the bot.
func buildUAIndex(bots []*Bot) map[byte][]*Bot {
	index := make(map[byte][]*Bot, 26)

	for _, bot := range bots {
		if bot.UA == "" {
			continue
		}

		firstChar := bot.UA[0]
		index[firstChar] = append(index[firstChar], bot)
	}

	for _, candidates := range index {
		sort.SliceStable(candidates, func(i, j int) bool {
			if len(candidates[i].UA) != len(candidates[j].UA) {
				return len(candidates[i].UA) > len(candidates[j].UA)
			}
			return candidates[i].Name < candidates[j].Name
		})
	}

	return index
}

// findBotByUA finds a bot by matching the UserAgent marker.
//
// The longest marker that matches wins, so that the more specific bot is
// preferred: a request that carries "AdsBot-Google-Mobile" belongs to
// "adsbot-mobile", not to "adsbot". Markers of the same length are decided
// by the ascending name of the bot, the order of the registry.
//
// The scan is one pass over the User-Agent: the byte index holds the bots
// whose marker starts with the byte of the position, sorted by the
// descending length of their marker, so the first candidate that matches at
// a position is the longest one that matches there.
func (v *Validator) findBotByUA(ua string) *Bot {
	if len(ua) == 0 {
		return nil
	}

	index := v.uaIndex.Load()
	var best *Bot

	for i := 0; i < len(ua); i++ {
		for _, bot := range (*index)[ua[i]] {
			if !markerAt(ua, i, bot.UA) {
				continue
			}
			if best == nil || preferredBot(bot, best) {
				best = bot
			}
			// The candidates of a byte are sorted by the descending length of
			// their marker: the first one that matches is the longest.
			break
		}
	}

	return best
}

// preferredBot reports whether the candidate is preferred to the bot that was
// found before: the longer marker wins, the smaller name breaks the tie.
func preferredBot(candidate, best *Bot) bool {
	if len(candidate.UA) != len(best.UA) {
		return len(candidate.UA) > len(best.UA)
	}
	return candidate.Name < best.Name
}
