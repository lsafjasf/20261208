package review

func (s *Service) BuildQueue() (QueueSnapshot, error) {
	var result QueueSnapshot
	err := s.Update(func(store *Store) error {
		snapshot, err := store.BuildQueue(s.now())
		if err != nil {
			return err
		}
		result = snapshot
		return store.SaveQueue(snapshot)
	})
	return result, err
}

func (s *Service) ExportTraining() (TrainingSet, error) {
	var result TrainingSet
	err := s.Update(func(store *Store) error {
		set := store.TrainingSet(s.now())
		result = set
		return store.SaveTraining(set)
	})
	return result, err
}

func (s *Service) UpgradeModel(modelVersion string) (UpgradeReport, error) {
	var result UpgradeReport
	err := s.Update(func(store *Store) error {
		report, err := store.UpgradeModel(modelVersion, s.now())
		if err != nil {
			return err
		}
		snapshot, err := store.BuildQueue(s.now())
		if err != nil {
			return err
		}
		if err := store.SaveQueue(snapshot); err != nil {
			return err
		}
		if err := store.SaveUpgradeReport(report); err != nil {
			return err
		}
		result = report
		return nil
	})
	return result, err
}

func (s *Service) Conflicts() ([]Conflict, error) {
	var result []Conflict
	err := s.Read(func(store *Store) error {
		result = append([]Conflict{}, store.Conflicts...)
		return nil
	})
	return result, err
}

func (s *Service) Snapshot() (Store, error) {
	var result Store
	err := s.Read(func(store *Store) error {
		result = *store
		return nil
	})
	return result, err
}
