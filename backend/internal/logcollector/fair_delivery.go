package logcollector

import "sort"

func deliveryBefore(a, b Event) bool {
	if a.Generation != b.Generation {
		return a.Generation < b.Generation
	}
	if a.StartOffset != b.StartOffset {
		return a.StartOffset < b.StartOffset
	}
	return a.EventID < b.EventID
}

// fairCandidates retains at most limit metadata heads per input. It scans the
// queue without copying/sorting the entire map or decrypting unselected records.
// Caller owns mu. Startup/recovery and ordered Pending keep their old ordering.
func (s *Store) fairCandidates(limit int) []Event {
	heads := map[string][]Event{}
	for _, e := range s.events {
		h := heads[e.InputID]
		at := sort.Search(len(h), func(i int) bool { return deliveryBefore(e, h[i]) })
		if at == limit {
			continue
		}
		if len(h) < limit {
			if h == nil {
				h = make([]Event, 0, limit)
			}
			h = append(h, Event{})
		}
		copy(h[at+1:], h[at:len(h)-1])
		h[at] = e
		heads[e.InputID] = h
	}
	ids := make([]string, 0, len(heads))
	for id := range heads {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return nil
	}
	next := sort.SearchStrings(ids, s.deliveryAfter)
	for next < len(ids) && ids[next] <= s.deliveryAfter {
		next++
	}
	next %= len(ids)
	selected := make([]Event, 0, limit)
	for visited := 0; len(selected) < limit && visited < limit*len(ids); visited++ {
		id := ids[(next+visited)%len(ids)]
		if h := heads[id]; len(h) > 0 {
			selected = append(selected, h[0])
			heads[id] = h[1:]
		}
	}
	return selected
}

// PendingFair rotates delivery attempts between inputs, including when an
// earlier attempt is rejected or unconfirmed. Rejected records stay durable;
// ordering within each input retains generation/offset precedence. The volatile
// cursor resets on reopen and is advanced only after selected originals verify.
func (s *Store) PendingFair(limit int) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 256 {
		return nil, ErrCapacity
	}
	events := s.fairCandidates(limit)
	for i, e := range events {
		loaded, err := s.readEvent(e.EventID)
		if err != nil {
			return nil, s.poison(err)
		}
		events[i] = loaded
	}
	if len(events) > 0 {
		s.deliveryAfter = events[len(events)-1].InputID
	}
	return events, nil
}
