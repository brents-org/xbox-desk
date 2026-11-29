package monitor

type Path struct {
	Adapter   uint64
	Source    uint32
	Target    uint32
	Active    bool
	Available bool
	Device    string
}

func Reattach(paths []Path, modelID string) ([]int, bool) {
	var keep []int
	used := map[[2]uint64]bool{}
	for i, path := range paths {
		if !path.Active {
			continue
		}
		if Matches(path.Device, modelID) {
			return nil, false
		}
		keep = append(keep, i)
		used[[2]uint64{path.Adapter, uint64(path.Source)}] = true
	}
	for i, path := range paths {
		if path.Active || !path.Available || !Matches(path.Device, modelID) {
			continue
		}
		if used[[2]uint64{path.Adapter, uint64(path.Source)}] {
			continue
		}
		return append(keep, i), true
	}
	return nil, false
}

func Detach(paths []Path, modelID string) ([]int, bool) {
	var keep []int
	found := false
	for i, path := range paths {
		if !path.Active {
			continue
		}
		if Matches(path.Device, modelID) {
			found = true
			continue
		}
		keep = append(keep, i)
	}
	if !found || len(keep) == 0 {
		return nil, false
	}
	return keep, true
}
