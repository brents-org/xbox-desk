package monitor

type Path struct {
	Adapter   uint64
	Source    uint32
	Target    uint32
	Active    bool
	Available bool
	Device    string
}

type sourceKey struct {
	adapter uint64
	source  uint32
}

func Reattach(paths []Path, modelID string) ([]int, bool) {
	var keep []int
	used := map[sourceKey]bool{}
	for i, path := range paths {
		if !path.Active {
			continue
		}
		if Matches(path.Device, modelID) {
			return nil, false
		}
		keep = append(keep, i)
		used[sourceKey{path.Adapter, path.Source}] = true
	}
	for i, path := range paths {
		if path.Active || !path.Available || !Matches(path.Device, modelID) {
			continue
		}
		if used[sourceKey{path.Adapter, path.Source}] {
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
