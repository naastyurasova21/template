package trip

import "math"

func validateCoordinates(latitude, longitude float64, field string) error {
	if math.IsNaN(latitude) || math.IsInf(latitude, 0) ||
		latitude < -90 || latitude > 90 {
		return newValidationError(field+".latitude", "must be in range [-90, 90]")
	}

	if math.IsNaN(longitude) || math.IsInf(longitude, 0) ||
		longitude < -180 || longitude > 180 {
		return newValidationError(field+".longitude", "must be in range [-180, 180]")
	}

	return nil
}
