package main

import "fmt"

func validateGeo(lon, lat float64) error {
	if lon < -180 || lon > 180 || lat < -85.05112878 || lat > 85.05112878 {
		return fmt.Errorf("ERR invalid longitude,latitude pair %f,%f", lon, lat)
	}
	return nil
}
