package main

import (
	"fmt"
	"math"
	"sort"
)

const (
	minLatitude  = -85.05112878
	maxLatitude  = 85.05112878
	minLongitude = -180.0
	maxLongitude = 180.0

	latitudeRange  = maxLatitude - minLatitude
	longitudeRange = maxLongitude - minLongitude
	earthRadius    = 6372797.560856
)

type coordinates struct {
	Latitude  float64
	Longitude float64
}

type hit struct {
	member string
	dist   float64
}

func validateGeo(lon, lat float64) error {
	if lon < minLongitude || lon > maxLongitude || lat < minLatitude || lat > maxLatitude {
		return fmt.Errorf("ERR invalid longitude,latitude pair %f,%f", lon, lat)
	}
	return nil
}

func spreadInt32ToInt64(v uint32) uint64 {
	result := uint64(v)
	result = (result | (result << 16)) & 0x0000FFFF0000FFFF
	result = (result | (result << 8)) & 0x00FF00FF00FF00FF
	result = (result | (result << 4)) & 0x0F0F0F0F0F0F0F0F
	result = (result | (result << 2)) & 0x3333333333333333
	result = (result | (result << 1)) & 0x5555555555555555
	return result
}

func interleave(x, y uint32) uint64 {
	xSpread := spreadInt32ToInt64(x)
	ySpread := spreadInt32ToInt64(y)
	yShifted := ySpread << 1
	return xSpread | yShifted
}

func compactInt64ToInt32(v uint64) uint32 {
	result := v & 0x5555555555555555
	result = (result | (result >> 1)) & 0x3333333333333333
	result = (result | (result >> 2)) & 0x0F0F0F0F0F0F0F0F
	result = (result | (result >> 4)) & 0x00FF00FF00FF00FF
	result = (result | (result >> 8)) & 0x0000FFFF0000FFFF
	result = (result | (result >> 16)) & 0x00000000FFFFFFFF
	return uint32(result)
}

func convertGridNumbersToCoordinates(gridLatitudeNumber, gridLongitudeNumber uint32) coordinates {
	gridLatitudeMin := minLatitude + latitudeRange*(float64(gridLatitudeNumber)/math.Pow(2, 26))
	gridLatitudeMax := minLatitude + latitudeRange*(float64(gridLatitudeNumber+1)/math.Pow(2, 26))
	gridLongitudeMin := minLongitude + longitudeRange*(float64(gridLongitudeNumber)/math.Pow(2, 26))
	gridLongitudeMax := minLongitude + longitudeRange*(float64(gridLongitudeNumber+1)/math.Pow(2, 26))

	latitude := (gridLatitudeMin + gridLatitudeMax) / 2
	longitude := (gridLongitudeMin + gridLongitudeMax) / 2

	return coordinates{Latitude: latitude, Longitude: longitude}
}

func geoEncode(long, lat float64) uint64 {
	normalizedLat := math.Pow(2, 26) * (lat - minLatitude) / latitudeRange
	normalizedLong := math.Pow(2, 26) * (long - minLongitude) / longitudeRange

	latInt := uint32(normalizedLat)
	lonInt := uint32(normalizedLong)
	return interleave(latInt, lonInt)
}

func geoDecode(geoCode uint64) coordinates {
	y := geoCode >> 1
	x := geoCode

	gridLatitudeNumber := compactInt64ToInt32(x)
	gridLongitudeNumber := compactInt64ToInt32(y)

	return convertGridNumbersToCoordinates(gridLatitudeNumber, gridLongitudeNumber)
}

func geoDist(c1, c2 coordinates) float64 {

	long1r := toRad(c1.Longitude)
	long2r := toRad(c2.Longitude)

	v := math.Sin((long2r - long1r) / 2)

	if v == 0.0 {
		return earthRadius * math.Abs(toRad(c2.Latitude)-toRad(c1.Latitude))
	}

	lat1r := toRad(c1.Latitude)
	lat2r := toRad(c2.Latitude)

	u := math.Sin((lat2r - lat1r) / 2)

	a := u*u + math.Cos(lat1r)*math.Cos(lat2r)*v*v

	return 2.0 * earthRadius * math.Asin(math.Sqrt(a))
}

func geoSearchRadius(lat, long, radius float64, scores map[string]float64) []string {
	var hits []hit
	for m, sc := range scores {
		c := geoDecode(uint64(sc))
		d := geoDist(coordinates{lat, long}, c)
		if d <= radius {
			hits = append(hits, hit{m, d})
		}
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].dist != hits[j].dist {
			return hits[i].dist < hits[j].dist
		}

		return hits[i].member < hits[j].member
	})

	names := make([]string, len(hits))
	for i, h := range hits {
		names[i] = h.member
	}

	return names
}

func toRad(deg float64) float64 {
	return deg * (math.Pi / 180)
}
