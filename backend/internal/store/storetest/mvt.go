package storetest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/mathieumaf/swisscoverage/backend/internal/store"
)

// A reader of Mapbox Vector Tiles (version 2.1), for the tests of the
// cells' tiles: enough of Protocol Buffers to read the layers, and the
// points of their features with their properties. A test reads a tile as a
// map would, without a library the program does not need.

// TileLayer is a layer of a vector tile.
type TileLayer struct {
	Version  uint64
	Extent   uint64
	Features []TileFeature
}

// TileFeature is a point of a layer, in the tile's units, from its top left
// corner, and its properties: string, float64, int64 (uint64 for an
// integer beyond it) or bool.
type TileFeature struct {
	X, Y       int64
	Properties map[string]any
}

// DecodeTile reads a vector tile whose features are single points. An empty
// tile has no layer.
func DecodeTile(data []byte) (map[string]TileLayer, error) {
	layers := map[string]TileLayer{}
	err := fields(data, func(number int, wire int, value uint64, bytes []byte) error {
		if number != 3 || wire != 2 {
			return fmt.Errorf("unexpected field %d of a tile", number)
		}
		name, layer, err := decodeLayer(bytes)
		if err != nil {
			return err
		}
		if _, ok := layers[name]; ok {
			return fmt.Errorf("two layers named %q", name)
		}
		layers[name] = layer
		return nil
	})
	return layers, err
}

func decodeLayer(data []byte) (string, TileLayer, error) {
	var name string
	layer := TileLayer{Extent: 4096}
	var keys []string
	var values []any
	var rawFeatures [][]byte
	err := fields(data, func(number int, wire int, value uint64, bytes []byte) error {
		switch number {
		case 15:
			layer.Version = value
		case 1:
			name = string(bytes)
		case 2:
			rawFeatures = append(rawFeatures, bytes)
		case 3:
			keys = append(keys, string(bytes))
		case 4:
			decoded, err := decodeValue(bytes)
			if err != nil {
				return err
			}
			values = append(values, decoded)
		case 5:
			layer.Extent = value
		default:
			return fmt.Errorf("unexpected field %d of a layer", number)
		}
		return nil
	})
	if err != nil {
		return "", TileLayer{}, err
	}
	for _, raw := range rawFeatures {
		feature, err := decodeFeature(raw, keys, values)
		if err != nil {
			return "", TileLayer{}, fmt.Errorf("layer %q: %w", name, err)
		}
		layer.Features = append(layer.Features, feature)
	}
	return name, layer, nil
}

func decodeValue(data []byte) (any, error) {
	var result any
	err := fields(data, func(number int, wire int, value uint64, bytes []byte) error {
		switch number {
		case 1:
			result = string(bytes)
		case 2:
			result = float64(math.Float32frombits(uint32(value)))
		case 3:
			result = math.Float64frombits(value)
		case 4:
			result = int64(value)
		case 5:
			// As an int64 when it fits: an encoder picks the type of an
			// integer from its sign.
			result = value
			if value <= math.MaxInt64 {
				result = int64(value)
			}
		case 6:
			result = int64(value>>1) ^ -int64(value&1)
		case 7:
			result = value != 0
		default:
			return fmt.Errorf("unexpected field %d of a value", number)
		}
		return nil
	})
	return result, err
}

func decodeFeature(data []byte, keys []string, values []any) (TileFeature, error) {
	feature := TileFeature{Properties: map[string]any{}}
	var tags, geometry []uint64
	var kind uint64
	err := fields(data, func(number int, wire int, value uint64, bytes []byte) error {
		switch number {
		case 1:
		case 2, 4:
			packed, err := varints(bytes)
			if err != nil {
				return err
			}
			if number == 2 {
				tags = packed
			} else {
				geometry = packed
			}
		case 3:
			kind = value
		default:
			return fmt.Errorf("unexpected field %d of a feature", number)
		}
		return nil
	})
	if err != nil {
		return TileFeature{}, err
	}
	if len(tags)%2 != 0 {
		return TileFeature{}, errors.New("an odd number of tags")
	}
	for index := 0; index < len(tags); index += 2 {
		if tags[index] >= uint64(len(keys)) || tags[index+1] >= uint64(len(values)) {
			return TileFeature{}, errors.New("a tag out of range")
		}
		key := keys[tags[index]]
		if _, ok := feature.Properties[key]; ok {
			return TileFeature{}, fmt.Errorf("the property %q twice", key)
		}
		feature.Properties[key] = values[tags[index+1]]
	}
	// One point: MoveTo, once, then its two coordinates, zigzag encoded.
	if kind != 1 || len(geometry) != 3 || geometry[0] != 1<<3|1 {
		return TileFeature{}, fmt.Errorf("not a single point: type %d, geometry %v", kind, geometry)
	}
	feature.X = int64(geometry[1]>>1) ^ -int64(geometry[1]&1)
	feature.Y = int64(geometry[2]>>1) ^ -int64(geometry[2]&1)
	return feature, nil
}

// fields calls visit with each field of a Protocol Buffers message: its
// number, its wire type, and its value, as a number or as bytes.
func fields(data []byte, visit func(number int, wire int, value uint64, bytes []byte) error) error {
	for len(data) > 0 {
		key, size := binary.Uvarint(data)
		if size <= 0 {
			return errors.New("a key that does not decode")
		}
		data = data[size:]
		number, wire := int(key>>3), int(key&7)
		var value uint64
		var bytes []byte
		switch wire {
		case 0:
			value, size = binary.Uvarint(data)
			if size <= 0 {
				return errors.New("a number that does not decode")
			}
			data = data[size:]
		case 1:
			if len(data) < 8 {
				return errors.New("a number cut short")
			}
			value, data = binary.LittleEndian.Uint64(data), data[8:]
		case 2:
			length, size := binary.Uvarint(data)
			if size <= 0 || length > uint64(len(data)-size) {
				return errors.New("bytes cut short")
			}
			bytes, data = data[size:size+int(length)], data[size+int(length):]
		case 5:
			if len(data) < 4 {
				return errors.New("a number cut short")
			}
			value, data = uint64(binary.LittleEndian.Uint32(data)), data[4:]
		default:
			return fmt.Errorf("wire type %d", wire)
		}
		if err := visit(number, wire, value, bytes); err != nil {
			return err
		}
	}
	return nil
}

func varints(data []byte) ([]uint64, error) {
	var result []uint64
	for len(data) > 0 {
		value, size := binary.Uvarint(data)
		if size <= 0 {
			return nil, errors.New("a packed number that does not decode")
		}
		result = append(result, value)
		data = data[size:]
	}
	return result, nil
}

// TileOf returns the tile of zoom z that holds a point in WGS84, and where in
// it the point is, in units of an extent of 4096, as Web Mercator places it.
func TileOf(z int, position store.WGS84) (x, y int, unitX, unitY float64) {
	size := float64(int(1) << z)
	column := (position.Longitude + 180) / 360 * size
	latitude := position.Latitude * math.Pi / 180
	row := (1 - math.Log(math.Tan(latitude)+1/math.Cos(latitude))/math.Pi) / 2 * size
	x, y = int(math.Floor(column)), int(math.Floor(row))
	return x, y, (column - float64(x)) * 4096, (row - float64(y)) * 4096
}
