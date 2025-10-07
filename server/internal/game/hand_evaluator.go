package game

import (
	"sort"
)

var rankStrength = map[string]int{
	"2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7,
	"8": 8, "9": 9, "T": 10, "J": 11, "Q": 12, "K": 13, "A": 14,
}

// HandRank encodes a comparable value for poker hands.
type HandRank struct {
	Category    int
	Tiebreakers []int
}

// Compare returns positive if hr is better than other, 0 if tie, negative otherwise.
func (hr HandRank) Compare(other HandRank) int {
	if hr.Category != other.Category {
		return hr.Category - other.Category
	}
	for i := 0; i < len(hr.Tiebreakers) && i < len(other.Tiebreakers); i++ {
		if hr.Tiebreakers[i] != other.Tiebreakers[i] {
			return hr.Tiebreakers[i] - other.Tiebreakers[i]
		}
	}
	return 0
}

// BestHand computes the best 5-card hand out of seven cards.
func BestHand(cards []Card) HandRank {
	if len(cards) < 5 {
		return HandRank{}
	}
	best := HandRank{}
	chosen := make([]Card, 5)
	var comb func(start, depth int)
	comb = func(start, depth int) {
		if depth == 5 {
			rank := evaluateFive(chosen)
			if rank.Compare(best) > 0 {
				best = rank
			}
			return
		}
		for i := start; i < len(cards)-(5-depth)+1; i++ {
			chosen[depth] = cards[i]
			comb(i+1, depth+1)
		}
	}
	comb(0, 0)
	return best
}

func evaluateFive(cards []Card) HandRank {
	ranks := make([]int, 5)
	suitCounts := map[string]int{}
	rankCounts := map[int]int{}
	for i, c := range cards {
		val := rankStrength[c.Rank]
		ranks[i] = val
		rankCounts[val]++
		suitCounts[c.Suit]++
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ranks)))
	isFlush := false
	for _, cnt := range suitCounts {
		if cnt == 5 {
			isFlush = true
			break
		}
	}

	isStraight, straightHigh := detectStraight(ranks)

	if isStraight && isFlush {
		return HandRank{Category: 8, Tiebreakers: []int{straightHigh}}
	}

	// four of a kind
	if val, ok := findOfAKind(rankCounts, 4); ok {
		kicker := highestExcluding(ranks, []int{val})
		return HandRank{Category: 7, Tiebreakers: []int{val, kicker}}
	}

	// full house
	if trips, ok := findOfAKind(rankCounts, 3); ok {
		// remove trips from map to find pair
		temp := make(map[int]int, len(rankCounts))
		for k, v := range rankCounts {
			temp[k] = v
		}
		temp[trips] = 0
		if pair, ok := findOfAKind(temp, 2); ok {
			return HandRank{Category: 6, Tiebreakers: []int{trips, pair}}
		}
	}

	if isFlush {
		return HandRank{Category: 5, Tiebreakers: append([]int{}, ranks...)}
	}

	if isStraight {
		return HandRank{Category: 4, Tiebreakers: []int{straightHigh}}
	}

	if trips, ok := findOfAKind(rankCounts, 3); ok {
		kickers := highestMultipleExcluding(ranks, []int{trips}, 2)
		return HandRank{Category: 3, Tiebreakers: append([]int{trips}, kickers...)}
	}

	pairVals := findAllPairs(rankCounts)
	if len(pairVals) >= 2 {
		sort.Sort(sort.Reverse(sort.IntSlice(pairVals)))
		topTwo := pairVals[:2]
		kicker := highestExcluding(ranks, topTwo)
		return HandRank{Category: 2, Tiebreakers: []int{topTwo[0], topTwo[1], kicker}}
	}

	if len(pairVals) == 1 {
		pair := pairVals[0]
		kickers := highestMultipleExcluding(ranks, []int{pair}, 3)
		return HandRank{Category: 1, Tiebreakers: append([]int{pair}, kickers...)}
	}

	return HandRank{Category: 0, Tiebreakers: append([]int{}, ranks...)}
}

func detectStraight(ranks []int) (bool, int) {
	dedup := uniqueInts(ranks)
	if len(dedup) < 5 {
		return false, 0
	}
	sort.Sort(sort.Reverse(sort.IntSlice(dedup)))
	// handle wheel straight (A-5)
	if containsAll(dedup, []int{14, 5, 4, 3, 2}) {
		return true, 5
	}
	for i := 0; i <= len(dedup)-5; i++ {
		seq := dedup[i : i+5]
		valid := true
		for j := 0; j < 4; j++ {
			if seq[j]-1 != seq[j+1] {
				valid = false
				break
			}
		}
		if valid {
			return true, seq[0]
		}
	}
	return false, 0
}

func uniqueInts(vals []int) []int {
	seen := map[int]struct{}{}
	out := make([]int, 0, len(vals))
	for _, v := range vals {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out
}

func containsAll(vals []int, targets []int) bool {
	set := map[int]struct{}{}
	for _, v := range vals {
		set[v] = struct{}{}
	}
	for _, t := range targets {
		if _, ok := set[t]; !ok {
			return false
		}
	}
	return true
}

func findOfAKind(counts map[int]int, n int) (int, bool) {
	var best int
	found := false
	for val, cnt := range counts {
		if cnt >= n && (!found || val > best) {
			best = val
			found = true
		}
	}
	return best, found
}

func findAllPairs(counts map[int]int) []int {
	out := []int{}
	for val, cnt := range counts {
		if cnt >= 2 {
			out = append(out, val)
		}
	}
	return out
}

func highestExcluding(ranks []int, exclude []int) int {
	exSet := map[int]struct{}{}
	for _, e := range exclude {
		exSet[e] = struct{}{}
	}
	for _, r := range ranks {
		if _, ok := exSet[r]; !ok {
			return r
		}
	}
	return 0
}

func highestMultipleExcluding(ranks []int, exclude []int, count int) []int {
	exSet := map[int]struct{}{}
	for _, e := range exclude {
		exSet[e] = struct{}{}
	}
	out := []int{}
	for _, r := range ranks {
		if len(out) == count {
			break
		}
		if _, ok := exSet[r]; ok {
			continue
		}
		// prevent duplicates in output
		found := false
		for _, existing := range out {
			if existing == r {
				found = true
				break
			}
		}
		if !found {
			out = append(out, r)
		}
	}
	for len(out) < count {
		out = append(out, 0)
	}
	return out
}
