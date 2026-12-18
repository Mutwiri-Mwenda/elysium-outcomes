package hip4

// latestObservation retrieves a defensive copy of the
// latest stored market observation.
func (s *MarketStream) latestObservation(
	key streamSubscriptionKey,
) (MarketObservation, bool) {
	snapshot, exists, fresh := s.store.get(key)

	if !exists {
		return MarketObservation{}, false
	}

	return MarketObservation{
		Book:               snapshot.Book,
		ReceivedAt:         snapshot.ReceivedAt,
		Generation:         snapshot.Generation,
		InterestGeneration: snapshot.InterestGeneration,
		Fresh:              fresh,
	}, true
}
